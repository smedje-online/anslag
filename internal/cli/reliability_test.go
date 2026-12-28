package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func assertInspectionFailure(t *testing.T, reason string) {
	t.Helper()
	got := invokeJSON(t, 1, "status", "status", "--json")
	verbose := invokeJSON(t, 1, "status", "status", "--json", "--verbose")
	code, out, stderr := invoke("status")
	if code != 1 || out != "" || stderr != "Error: "+got.Error.Message+"\n" ||
		got.Error.Message != verbose.Error.Message || !strings.Contains(got.Error.Message, reason) {
		t.Fatalf("unexpected inspection failure: exit=%d, stdout=%q, stderr=%q, JSON=%+v, verbose=%+v",
			code, out, stderr, got.Error, verbose.Error)
	}
}

func TestSparseCheckoutInspectionFailure(t *testing.T) {
	for _, mode := range []string{"--no-sparse-index", "--sparse-index"} {
		t.Run(mode, func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			repo.write("selected/file", "selected\n")
			repo.write("outside/tracked", "original\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "Initial")
			repo.run("sparse-checkout", "set", "--cone", mode, "selected")
			index := repo.run("ls-files", "-t", "--sparse")
			want := "S outside/tracked"
			if mode == "--sparse-index" {
				want = "S outside/"
			}
			if !strings.HasPrefix(index, want+"\n") {
				t.Fatalf("unexpected sparse index fixture: %q, want prefix %q", index, want)
			}
			repo.write("outside/tracked", "modified outside the selected directories\n")

			paths := []string{".git/index", ".git/config", ".git/HEAD"}
			before := readMetadataFiles(t, repo.root, paths)
			assertInspectionFailure(t, "sparse checkout")
			if after := readMetadataFiles(t, repo.root, paths); !reflect.DeepEqual(before, after) {
				t.Fatal("inspection modified original Git metadata")
			}
		})
	}
}

func TestExternalFilterDisagreement(t *testing.T) {
	for _, test := range []struct {
		name        string
		worktree    string
		filtered    string
		gitModified bool
	}{
		{"false clean", "before", "after!", true},
		{"false dirty", "after!", "before", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			repo.write("filtered.txt", "before\n")
			repo.write(".gitattributes", "filtered.txt filter=Test.Driver\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "Initial")
			repo.write(".git/probe", "#!/bin/sh\nprintf ran > .git/ran-clean\nprintf '"+test.filtered+"\\n'\n")
			repo.run("config", "filter.Test.Driver.clean", "./.git/probe")
			repo.write("filtered.txt", test.worktree+"\n")
			changedTime := time.Now().Add(2 * time.Second)
			if err := os.Chtimes(filepath.Join(repo.root, "filtered.txt"), changedTime, changedTime); err != nil {
				t.Fatal(err)
			}

			// Only native Git on this harmless fixture may execute the filter.
			native := repo.run("--no-optional-locks", "status", "--porcelain")
			if test.gitModified != (native == " M filtered.txt") ||
				!test.gitModified && native != "" {
				t.Fatalf("fixture native status = %q", native)
			}
			repo.remove(".git/ran-clean")
			assertInspectionFailure(t, "Git filter")
			assertNoMarkers(t, repo.root, "clean")
		})
	}
}

func TestIndexFlagsCannotHideTrackedChanges(t *testing.T) {
	for _, flag := range []string{"skip-worktree", "assume-unchanged"} {
		t.Run(flag, func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			repo.write("tracked", "before\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "Initial")
			repo.run("update-index", "--"+flag, "tracked")
			repo.write("tracked", "changed\n")
			assertInspectionFailure(t, flag)
		})
	}
}

func TestExternalFiltersOutsideComparisonAreAllowed(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("deleted.txt", "before\n")
	repo.write("smudge.txt", "before\n")
	repo.write("plain.txt", "before\n")
	repo.write(".gitattributes", "deleted.txt filter=active\nuntracked.txt filter=active\nsmudge.txt filter=checkout\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")

	repo.write(".git/probe", "#!/bin/sh\nprintf ran > .git/ran-filter\ncat\n")
	repo.run("config", "filter.active.clean", "./.git/probe")
	repo.run("config", "filter.checkout.smudge", "./.git/probe")
	repo.remove("deleted.txt")
	repo.write("untracked.txt", "untracked\n")
	repo.write("smudge.txt", "changed\n")
	repo.write("plain.txt", "changed\n")
	status := readStatus(t)
	if status.Clean || len(status.Changes) != 4 ||
		status.Counts.Modified != 2 || status.Counts.Untracked != 1 || status.Counts.Deleted != 1 {
		t.Fatalf("unexpected status with unused filters: %+v", status)
	}
	assertNoMarkers(t, repo.root, "filter")

	// Git's effective attributes include macros and info/attributes.
	repo.write(".git/info/attributes", "[attr]normalized filter=active\nplain.txt normalized\n")
	assertInspectionFailure(t, `"plain.txt"`)
	assertNoMarkers(t, repo.root, "filter")

	repo.run("config", "--add", "filter.active.clean", "")
	if got := readStatus(t); got.Counts != status.Counts {
		t.Fatalf("disabled driver changed the status: %+v", got)
	}
	assertNoMarkers(t, repo.root, "filter")
}

func TestExternalWorktreeRetainsDiscoveredRepository(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.run("branch", "-m", "original")
	repo.write("original.txt", "original content\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Original repository")
	head := repo.run("rev-parse", "HEAD")

	other := fixture{t, repo.git, t.TempDir()}
	other.init()
	other.write("other.txt", "other content\n")
	other.run("add", ".")
	other.run("commit", "-qm", "Other repository")
	other.write("original.txt", "modified in the intended working tree\n")
	repo.write(".git/info/exclude", "other.txt\n")
	repo.run("config", "core.worktree", filepath.ToSlash(other.root))
	if got := repo.run("rev-parse", "--show-toplevel"); filepath.ToSlash(got) != filepath.ToSlash(other.root) {
		t.Fatalf("native Git found root %q, want %q", got, other.root)
	}

	paths := []string{".git/index", ".git/config", ".git/HEAD"}
	originalBefore := readMetadataFiles(t, repo.root, paths)
	otherBefore := readMetadataFiles(t, other.root, paths)
	status := readStatus(t)
	if status.Branch == nil || *status.Branch != "original" || status.Head == nil || *status.Head != head ||
		filepath.ToSlash(status.Root) != filepath.ToSlash(other.root) || status.Clean || len(status.Changes) != 1 ||
		status.Changes[0].Path != "original.txt" || status.Changes[0].Code != ".M" {
		t.Fatalf("status mixed distinct repositories: %+v", status)
	}
	if !reflect.DeepEqual(originalBefore, readMetadataFiles(t, repo.root, paths)) ||
		!reflect.DeepEqual(otherBefore, readMetadataFiles(t, other.root, paths)) {
		t.Fatal("inspection modified original Git metadata")
	}
}
