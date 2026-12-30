package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/gitrepo"
)

type fixture struct {
	t    *testing.T
	git  string
	root string
}

func gitFixture(t *testing.T) fixture {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("Git is not installed")
	}
	home := t.TempDir()
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(strings.ToUpper(key), "GIT_") {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	return fixture{t, path, root}
}

func (f fixture) cmd(args ...string) ([]byte, error) {
	cmd := exec.Command(f.git, args...)
	cmd.Dir = f.root
	return cmd.CombinedOutput()
}

func (f fixture) run(args ...string) string {
	f.t.Helper()
	out, err := f.cmd(args...)
	if err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSuffix(strings.TrimSuffix(string(out), "\n"), "\r")
}

func (f fixture) init(extra ...string) {
	f.t.Helper()
	f.run(append([]string{"init", "--quiet", "--template=", "-b", "main"}, extra...)...)
	f.run("config", "user.name", "Anslag Test")
	f.run("config", "user.email", "test@example.invalid")
	f.run("config", "commit.gpgSign", "false")
	f.run("config", "core.autocrlf", "false")
	f.run("config", "core.fsmonitor", "false")
}

func (f fixture) write(path, content string) {
	f.t.Helper()
	full := filepath.Join(f.root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0700); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) remove(path string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.root, path)); err != nil {
		f.t.Fatal(err)
	}
}

func readStatus(t *testing.T) gitrepo.Status {
	t.Helper()
	out := invokeJSON(t, 0, "status", "status", "--json", "--verbose")
	var status gitrepo.Status
	if err := json.Unmarshal(out.Data, &status); err != nil {
		t.Fatal(err)
	}
	return status
}

func assertJSONStatusModes(t *testing.T, detail gitrepo.Status) {
	t.Helper()
	var compact, verbose map[string]json.RawMessage
	for _, mode := range []struct {
		args []string
		dest *map[string]json.RawMessage
	}{
		{[]string{"status", "--json"}, &compact},
		{[]string{"status", "--json", "--verbose"}, &verbose},
	} {
		out := invokeJSON(t, 0, "status", mode.args...)
		if err := json.Unmarshal(out.Data, mode.dest); err != nil {
			t.Fatal(err)
		}
		if evidence := (*mode.dest)["evidence"]; evidence != nil {
			var summary map[string]json.RawMessage
			if err := json.Unmarshal(evidence, &summary); err != nil ||
				(summary["checks"] != nil) != (len(mode.args) == 3) {
				t.Fatalf("incorrect status evidence detail: %s", evidence)
			}
			delete(summary, "checks")
			(*mode.dest)["evidence"], _ = json.Marshal(summary)
		}
		if strings.Contains(string(out.Data), "fixture-secret") {
			t.Fatalf("status includes credentials: %s", out.Data)
		}
	}
	if compact["root"] != nil || compact["changes"] != nil {
		t.Fatalf("compact JSON includes detailed fields: %v", compact)
	}
	var root string
	if err := json.Unmarshal(verbose["root"], &root); err != nil || root != detail.Root {
		t.Fatalf("verbose JSON root = %q (%v), want %q", root, err, detail.Root)
	}
	var paths []gitrepo.Change
	if err := json.Unmarshal(verbose["changes"], &paths); err != nil || !reflect.DeepEqual(paths, detail.Changes) {
		t.Fatalf("verbose JSON changes = %+v (%v), want %+v", paths, err, detail.Changes)
	}
	delete(verbose, "root")
	delete(verbose, "changes")
	if !reflect.DeepEqual(compact, verbose) {
		t.Fatalf("JSON summaries differ: compact %v, verbose %v", compact, verbose)
	}
	var counts map[string]int
	if err := json.Unmarshal(compact["counts"], &counts); err != nil {
		t.Fatal(err)
	}
	c := detail.Counts
	want := map[string]int{
		"staged": c.Staged, "unstaged": c.Unstaged, "added": c.Added, "modified": c.Modified,
		"deleted": c.Deleted, "untracked": c.Untracked, "renamed": c.Renamed, "copied": c.Copied,
		"type_changed": c.TypeChanged, "conflicts": c.Conflicts,
	}
	if !reflect.DeepEqual(counts, want) {
		t.Fatalf("unexpected aggregate counts: got %v, want %v", counts, want)
	}
}

func TestCleanAndChangedWorktree(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	for _, path := range []string{"stage", "work", "both", "old name", "remove", "staged removal", "sub/file"} {
		repo.write(path, "initial content\n")
	}
	repo.write(".gitignore", "*.ignore\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	head := repo.run("rev-parse", "HEAD")
	clean := readStatus(t)
	if !clean.Clean || clean.Detached || clean.Branch == nil || *clean.Branch != "main" ||
		clean.Head == nil || *clean.Head != head || clean.ShortHead == nil || *clean.ShortHead != head[:7] ||
		clean.Root != filepath.ToSlash(repo.root) && clean.Root != repo.root ||
		clean.Name != filepath.Base(repo.root) || clean.Configuration || clean.Changes == nil || len(clean.Changes) != 0 ||
		clean.Counts != (gitrepo.Counts{}) {
		t.Fatalf("unexpected clean status: %+v", clean)
	}
	assertJSONStatusModes(t, clean)
	wantClean := "Repository     " + clean.Name + "\nBranch         main\nRevision       " + head[:7] +
		"\nWorking tree   clean\nConfiguration  not found\n"
	if code, out, stderr := invoke("status"); code != 0 || stderr != "" || out != wantClean {
		t.Fatalf("compact clean status: exit=%d, stdout=%q, stderr=%q", code, out, stderr)
	}
	if code, out, stderr := invoke("status", "--verbose"); code != 0 || stderr != "" ||
		!strings.Contains(out, clean.Root) || !strings.Contains(out, head) ||
		!strings.Contains(out, "\nChanges\n  Added        0\n") ||
		!strings.Contains(out, "\nStaging\n  Staged       0\n  Unstaged     0\n") ||
		strings.Contains(out, "Evidence") || strings.Contains(out, "Paths (") {
		t.Fatalf("verbose clean status: exit=%d, stdout=%q, stderr=%q", code, out, stderr)
	}
	if repo.run("remote") != "" {
		t.Fatal("fixture unexpectedly has a remote")
	}

	repo.write("stage", "changed in index\n")
	repo.write("both", "also changed in index\n")
	repo.run("add", "stage", "both")
	repo.write("both", "another change in the worktree\n")
	repo.write("work", "only in worktree\n")
	repo.run("mv", "old name", "renamed æ")
	repo.remove("remove")
	repo.run("rm", "-q", "staged removal")
	repo.write("anslag.yaml", "version: 1\nverification: [{id: never-run, command: never-run}]\n")
	repo.write("sub/odd æ name", "untracked\n")
	repo.write("sub/file.ignore", "ignored\n")
	repo.write(".git/info/exclude", "private.tmp\n")
	repo.write("private.tmp", "ignored by local exclude\n")
	repo.run("remote", "add", "origin", "https://example:fixture-secret@example.invalid/private")

	t.Chdir(filepath.Join(repo.root, "sub"))
	dirty := readStatus(t)
	wantCounts := gitrepo.Counts{Staged: 4, Unstaged: 3, Modified: 3, Deleted: 2, Untracked: 2, Renamed: 1}
	if dirty.Clean || !dirty.Configuration || dirty.Counts != wantCounts || dirty.Root != clean.Root {
		t.Fatalf("unexpected dirty summary: %+v", dirty)
	}
	want := map[string]string{
		"stage": "M.", "work": ".M", "both": "MM", "renamed æ": "R.", "remove": ".D",
		"staged removal": "D.", "anslag.yaml": "??", "sub/odd æ name": "??",
	}
	got := make(map[string]string)
	for _, change := range dirty.Changes {
		got[change.Path] = change.Code
		if change.Code == "R." && (change.OriginalPath != "old name" || change.Index != "renamed") {
			t.Fatalf("unexpected rename: %+v", change)
		}
		if change.Code == "MM" && (change.Index != "modified" || change.Worktree != "modified") {
			t.Fatalf("mixed change lost a classification: %+v", change)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes: got %v, want %v", got, want)
	}
	assertJSONStatusModes(t, dirty)
	for _, args := range [][]string{{"status"}, {"status", "--verbose"}} {
		code, out, stderr := invoke(args...)
		if code != 0 || stderr != "" || strings.Contains(out, "fixture-secret") || !strings.Contains(out, "Evidence       0/1 reusable") {
			t.Fatalf("exit=%d, stdout=%q, stderr=%q", code, out, stderr)
		}
	}
	_, out, _ := invoke("status")
	wantDirty := "Repository     " + dirty.Name + "\nBranch         main\nRevision       " + head[:7] + "\nWorking tree   dirty\n\n" +
		"Changes\n  Modified     3\n  Deleted      2\n  Untracked    2\n  Renamed      1\n\nConfiguration  valid\nAuthorisation  untrusted\nEvidence       0/1 reusable\n"
	if out != wantDirty {
		t.Fatalf("unexpected compact output:\n%s", out)
	}
	_, out, _ = invoke("status", "--verbose")
	for _, text := range []string{dirty.Root, head, `R.  "old name" -> "renamed æ"`, `MM  "both"`} {
		if !strings.Contains(out, text) {
			t.Fatalf("verbose output lacks %q:\n%s", text, out)
		}
	}
	changes := "\nChanges\n  Added        0\n  Modified     3\n  Deleted      2\n  Untracked    2\n  Renamed      1\n" +
		"  Copied       0\n  Type changed 0\n  Conflicts    0\n"
	staging := "\nStaging\n  Staged       4\n  Unstaged     3\n"
	if !strings.Contains(out, changes+staging) {
		t.Fatalf("verbose output does not separate change types from staging:\n%s", out)
	}
}

func TestUnbornAndDetachedHead(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	status := readStatus(t)
	if !status.Clean || status.Head != nil || status.ShortHead != nil || status.Detached ||
		status.Branch == nil || *status.Branch != "main" {
		t.Fatalf("unborn: %+v", status)
	}
	repo.write("first", "content")
	repo.run("add", "first")
	status = readStatus(t)
	if status.Head != nil || status.Counts != (gitrepo.Counts{Staged: 1, Added: 1}) || len(status.Changes) != 1 || status.Changes[0].Code != "A." {
		t.Fatalf("unborn with staged file: %+v", status)
	}
	if code, out, stderr := invoke("status"); code != 0 || stderr != "" ||
		!strings.Contains(out, "\nChanges\n  Added        1\n\nConfiguration  not found\n") {
		t.Fatalf("compact staged addition: exit=%d, stdout=%q, stderr=%q", code, out, stderr)
	}
	repo.write("first", "modified after staging")
	status = readStatus(t)
	if status.Counts != (gitrepo.Counts{Staged: 1, Unstaged: 1, Added: 1, Modified: 1}) ||
		len(status.Changes) != 1 || status.Changes[0].Code != "AM" {
		t.Fatalf("staged addition with an unstaged modification: %+v", status)
	}
	repo.run("add", "first")
	repo.run("commit", "-qm", "Initial")
	repo.run("checkout", "--detach", "-q")
	status = readStatus(t)
	if status.Head == nil || status.Branch != nil || !status.Detached || !status.Clean {
		t.Fatalf("detached: %+v", status)
	}
}

func TestUnusualFilenames(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fixture uses names disallowed on Windows")
	}
	repo := gitFixture(t)
	repo.init()
	old := "old \tname\næ"
	newName := " new \nname\t"
	invalid := "byte-\xff.txt"
	repo.write(old, "initial")
	repo.run("add", "--", old)
	repo.run("commit", "-qm", "Initial")
	repo.run("mv", "--", old, newName)
	repo.write(invalid, "untracked")
	status := readStatus(t)
	if len(status.Changes) != 2 || status.Changes[0].Path != newName || status.Changes[0].OriginalPath != old ||
		status.Changes[1].PathBase64 != base64.StdEncoding.EncodeToString([]byte(invalid)) {
		t.Fatalf("unusual paths not preserved: %+v", status.Changes)
	}
	_, out, _ := invoke("status", "--verbose")
	for _, path := range []string{old, newName, invalid} {
		if !strings.Contains(out, strconv.Quote(path)) {
			t.Fatalf("verbose output lacks escaped %q:\n%s", path, out)
		}
	}
}

func TestConflictClassification(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("conflict", "base\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Base")
	repo.run("checkout", "-qb", "side")
	repo.write("conflict", "side\n")
	repo.run("commit", "-qam", "Side")
	repo.run("checkout", "-q", "main")
	repo.write("conflict", "main\n")
	repo.run("commit", "-qam", "Main")
	if out, err := repo.cmd("merge", "side"); err == nil || !bytes.Contains(out, []byte("CONFLICT")) {
		t.Fatalf("fixture merge did not produce the expected conflict: %s (%v)", out, err)
	}
	status := readStatus(t)
	if status.Clean || status.Counts != (gitrepo.Counts{Conflicts: 1}) || len(status.Changes) != 1 ||
		status.Changes[0].Code != "UU" || status.Changes[0].Index != "unmerged" {
		t.Fatalf("unexpected conflict: %+v", status)
	}
}

func TestStatusFailures(t *testing.T) {
	t.Run("outside Git", func(t *testing.T) {
		gitFixture(t)
		out := invokeJSON(t, 2, "status", "status", "--json")
		if out.Error.Message != "Run anslag status from a Git working tree." {
			t.Fatalf("unexpected diagnostic: %s", out.Error.Message)
		}
	})
	t.Run("bare repository", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init("--bare")
		invokeJSON(t, 2, "status", "status", "--json")
	})
	t.Run("corrupt index", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init()
		repo.write(".git/index", "invalid index data")
		out := invokeJSON(t, 1, "status", "status", "--json")
		if !strings.Contains(out.Error.Message, "Check the index") {
			t.Fatalf("unexpected diagnostic: %s", out.Error.Message)
		}
	})
	t.Run("missing HEAD object", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init()
		repo.write(".git/refs/heads/main", strings.Repeat("a", 40)+"\n")
		invokeJSON(t, 1, "status", "status", "--json")
	})
	t.Run("temporary directory inside worktree", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init()
		for _, variable := range []string{"TMPDIR", "TMP", "TEMP"} {
			t.Setenv(variable, repo.root)
		}
		out := invokeJSON(t, 3, "status", "status", "--json")
		if !strings.Contains(out.Error.Message, "temporary directory") {
			t.Fatalf("unexpected diagnostic: %s", out.Error.Message)
		}
	})
}

func TestSplitIndexStaysReadOnly(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("split", "base content")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	repo.run("update-index", "--split-index")
	shared := repo.run("rev-parse", "--shared-index-path")
	if shared == "" {
		t.Fatal("fixture index is not split")
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(repo.root, shared), old, old); err != nil {
		t.Fatal(err)
	}
	paths := []string{".git/index", shared, ".git/config", ".git/HEAD"}
	before := readMetadataFiles(t, repo.root, paths)
	repo.write("split", "unstaged change")
	if status := readStatus(t); status.Counts.Modified != 1 {
		t.Fatalf("unexpected split index status: %+v", status)
	}
	after := readMetadataFiles(t, repo.root, paths)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection modified original Git metadata\nbefore: %+v\nafter: %+v", before, after)
	}
}

func TestLinkedWorktree(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("tracked", "base")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	linked := filepath.Join(t.TempDir(), "linked")
	repo.run("worktree", "add", "-qb", "linked", linked)
	t.Chdir(linked)
	worktree := fixture{t, repo.git, linked}
	worktree.write("tracked", "changed from the linked worktree")
	repo.write(".git/info/exclude", "local.tmp\n")
	worktree.write("local.tmp", "ignored")
	got := readStatus(t)
	if got.Name != "linked" || got.Branch == nil || *got.Branch != "linked" ||
		got.Counts != (gitrepo.Counts{Unstaged: 1, Modified: 1}) {
		t.Fatalf("unexpected linked worktree status: %+v", got)
	}
}

func TestSHA256Worktree(t *testing.T) {
	repo := gitFixture(t)
	repo.init("--object-format=sha256")
	repo.write("tracked", "base")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	got := readStatus(t)
	if !got.Clean || got.Head == nil || len(*got.Head) != 64 || *got.Head != repo.run("rev-parse", "HEAD") {
		t.Fatalf("unexpected SHA-256 repository status: %+v", got)
	}
}

type fileState struct {
	Data  string
	Mtime time.Time
}

func readMetadataFiles(t *testing.T, root string, paths []string) []fileState {
	t.Helper()
	var states []fileState
	for _, path := range paths {
		full := filepath.Join(root, path)
		data, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(full)
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, fileState{string(data), info.ModTime()})
	}
	if _, err := os.Stat(filepath.Join(root, ".git", "index.lock")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected index lock: %v", err)
	}
	return states
}
