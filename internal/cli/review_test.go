package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/project"
	"github.com/smedje-online/anslag/internal/review"
)

type reviewResponse struct {
	Mode     string           `json:"mode"`
	Material string           `json:"material"`
	Manifest *review.Manifest `json:"manifest"`
	Summary  *review.Summary  `json:"review"`
}

func reviewJSON(t *testing.T, want int, flags ...string) (reviewResponse, string) {
	t.Helper()
	code, out, stderr := invoke(append([]string{"review", "--json"}, flags...)...)
	var envelope response
	if err := json.Unmarshal([]byte(out), &envelope); err != nil || code != want || stderr != "" ||
		envelope.SchemaVersion != 1 || envelope.Command != "review" || envelope.OK != (want == 0) {
		t.Fatalf("exit %d, wanted %d: %s %s (%v)", code, want, out, stderr, err)
	}
	var data reviewResponse
	if envelope.Data != nil {
		if err := json.Unmarshal(envelope.Data, &data); err != nil {
			t.Fatal(err)
		}
	}
	if want != 0 && (envelope.Error == nil || envelope.Error.ExitCode != want) {
		t.Fatalf("missing error information: %s", out)
	}
	return data, out
}

func TestReviewRevisionRoundTrip(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			repo := gitFixture(t)
			repo.init("--object-format=" + format)
			repo.write("remove", "deleted\n")
			repo.write("tracked", "baseline\n")
			repo.write("assignment.md", "Assignment\n")
			repo.write(".gitignore", "/ignored\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "baseline")
			base := repo.run("rev-parse", "HEAD")
			repo.run("branch", "moving-base")
			repo.write("committed", "committed change\n")
			repo.run("add", "committed")
			repo.run("commit", "-qm", "candidate commit")
			repo.write("tracked", "staged change\n")
			repo.run("add", "tracked")
			repo.write("tracked", "unstaged final bytes\r\n")
			repo.write("staged", "staged addition\n")
			repo.run("add", "staged")
			repo.run("rm", "remove")
			repo.write("binary", "\x00\x01\xff")
			repo.write("ignored", "do not include\n")
			repo.write("extra.md", "additional assignment\n")
			if runtime.GOOS != "windows" {
				if err := os.Symlink("tracked", filepath.Join(repo.root, "link")); err != nil {
					t.Fatal(err)
				}
			}
			indexBefore := readFixtureFile(t, repo.root, ".git/index")
			first, _ := reviewJSON(t, 0, "--base", "moving-base", "--id", "Task-01", "--assignment", "assignment.md",
				"--assignment", "extra.md", "--verbose")
			r0 := first.Manifest
			if r0 == nil || r0.Revision == nil || *r0.Revision != 0 || r0.Baseline != base ||
				len(r0.Assignments) != 2 || r0.Complete.Binary != 1 || r0.Previous != nil {
				t.Fatalf("unexpected initial manifest: %+v", r0)
			}
			if got := readFixtureFile(t, repo.root, ".git/index"); got != indexBefore {
				t.Fatal("review modified the real index")
			}
			reviewJSON(t, 0, "--validate", r0.ID)
			originalManifest := readFixtureFile(t, repo.root, first.Material+"manifest.json")
			originalPatch := readFixtureFile(t, repo.root, first.Material+"complete.diff")
			for _, content := range []string{"b/committed", "b/staged", "b/remove", "unstaged final bytes\r\n", "GIT binary patch"} {
				if !strings.Contains(originalPatch, content) {
					t.Fatalf("complete patch is missing %q:\n%s", content, originalPatch)
				}
			}
			if runtime.GOOS != "windows" && !strings.Contains(originalPatch, "new file mode 120000") {
				t.Fatalf("missing symlink mode:\n%s", originalPatch)
			}
			if strings.Contains(originalPatch, "b/ignored") || strings.Contains(originalPatch, "staged change") {
				t.Fatalf("wrong candidate bytes in patch:\n%s", originalPatch)
			}
			repo.write("binary", "\x00\x02\x03")
			repo.write("tracked", "remediation\n")
			if _, output := reviewJSON(t, 1, "--validate", "Task-01"); !strings.Contains(output, "candidate differs") {
				t.Fatalf("missing mismatch diagnostic: %s", output)
			}
			repo.run("branch", "-f", "moving-base", "HEAD")
			reviewJSON(t, 2, "--base", "HEAD", "--id", "Task-01")
			second, _ := reviewJSON(t, 0, "--base", "moving-base", "--id", "task-01", "--assignment", "assignment.md", "--verbose")
			r1 := second.Manifest
			if r1 == nil || r1.Revision == nil || *r1.Revision != 1 || r1.Baseline != base ||
				r1.Previous == nil || r1.Previous.ID != r0.ID || r1.Incremental == nil || r1.Incremental.Files != 2 {
				t.Fatalf("unexpected remediation manifest: %+v", r1)
			}
			assertPatchTrees(t, repo, base, first, second)
			if readFixtureFile(t, repo.root, first.Material+"manifest.json") != originalManifest ||
				readFixtureFile(t, repo.root, first.Material+"complete.diff") != originalPatch {
				t.Fatal("R0 was modified")
			}
			if shown, _ := reviewJSON(t, 0, "--show", r0.ID); shown.Mode != "historical" || shown.Summary.ID != r0.ID {
				t.Fatalf("wrong historical delivery: %+v", shown)
			}
			if shown, _ := reviewJSON(t, 0, "--show", "TASK-01"); shown.Summary.ID != r1.ID {
				t.Fatalf("wrong latest delivery: %+v", shown)
			}
			reviewJSON(t, 0, "--validate", r1.ID)
			repo.write("assignment.md", "damaged assignment\n")
			if _, output := reviewJSON(t, 1, "--validate", r1.ID); !strings.Contains(output, "assignment") {
				t.Fatalf("missing assignment diagnostic: %s", output)
			}
			repo.write("assignment.md", "Assignment\n")
			reviewJSON(t, 0, "--validate", r1.ID)
			repo.write(second.Material+"incremental.diff", "damaged")
			reviewJSON(t, 0, "--show", r1.ID) // Historical summary does not read the patch.
			if _, output := reviewJSON(t, 1, "--validate", r1.ID); !strings.Contains(output, "incremental.diff") {
				t.Fatalf("missing artifact diagnostic: %s", output)
			}
			repo.write(".git/index", "invalid live index")
			reviewJSON(t, 0, "--show", r0.ID, "--verbose")
		})
	}
}

func assertPatchTrees(t *testing.T, repo fixture, base string, first, second reviewResponse) {
	t.Helper()
	index := filepath.Join(t.TempDir(), "index")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(repo.git, args...)
		cmd.Dir = repo.root
		cmd.Env = append(os.Environ(), "GIT_INDEX_FILE="+index)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("read-tree", base)
	git("apply", "--cached", "--binary", first.Material+"complete.diff")
	if got := git("write-tree"); got != first.Manifest.CandidateTree {
		t.Fatalf("unexpected R0 tree: %s", got)
	}
	git("apply", "--cached", "--binary", second.Material+"incremental.diff")
	if got := git("write-tree"); got != second.Manifest.CandidateTree {
		t.Fatalf("unexpected incremental tree: %s", got)
	}
	git("read-tree", base)
	git("apply", "--cached", "--binary", second.Material+"complete.diff")
	if got := git("write-tree"); got != second.Manifest.CandidateTree {
		t.Fatalf("unexpected cumulative tree: %s", got)
	}
}

func TestReviewVerificationReferencesAndRemediation(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "cacheable", "cached-record")),
		fixtureCheck(t, "always", "controlled-record"))
	missing, _ := reviewJSON(t, 0, "--base", "HEAD")
	if missing.Summary.Verification.State != "missing" {
		t.Fatalf("missing evidence was not reported: %+v", missing)
	}
	assertAbsent(t, repo.root, "sequence")
	original, _ := reviewJSON(t, 0, "--base", "HEAD", "--verify")
	latest, _ := reviewJSON(t, 0, "--base", "HEAD", "--verify")
	results := latest.Summary.Verification.Checks
	if len(results) != 2 || results[0].Execution != "reused" || results[0].SourceRunID != original.Summary.Verification.Checks[0].RunID ||
		results[1].Execution != "executed" || results[1].Applicability != "applicable" || !results[1].Complete {
		t.Fatalf("incorrect verification results: %+v", results)
	}
	ordinary, _ := reviewJSON(t, 0, "--base", "HEAD")
	if ordinary.Summary.Verification.Checks[1].RunID != results[1].RunID {
		t.Fatalf("ordinary review did not use current evidence: %+v", ordinary)
	}
	repo.write(".outcome", "fail")
	failed, _ := reviewJSON(t, 1, "--base", "HEAD", "--verify")
	if failed.Summary == nil || failed.Summary.Verification.Checks[1].Outcome != "FAIL" {
		t.Fatalf("failed verification did not publish its result: %+v", failed)
	}
	ordinary, _ = reviewJSON(t, 0, "--base", "HEAD")
	if ordinary.Summary.Verification.Checks[1].Outcome != "FAIL" {
		t.Fatalf("ordinary review hid failure: %+v", ordinary)
	}
	// Validation has no dependence on the mutable current reference file.
	repo.write(currentFixturePath, "{damaged")
	reviewJSON(t, 0, "--validate", latest.Summary.ID)
	reviewJSON(t, 1, "--base", "HEAD")
	repo.write("review/anslag/evidence/"+results[0].SourceRunID+"/cacheable.stdout.log", "damaged original log")
	if _, out := reviewJSON(t, 1, "--validate", latest.Summary.ID); !strings.Contains(out, "evidence integrity is compromised") {
		t.Fatalf("missing original evidence diagnostic: %s", out)
	}
	reviewJSON(t, 0, "--show", latest.Summary.ID)
	repo.remove(".outcome")
	// An authorised fresh run can repair the current references without
	// repairing or promoting the historically damaged evidence.
	restored, _ := reviewJSON(t, 0, "--base", "HEAD", "--verify")
	reviewJSON(t, 0, "--validate", restored.Summary.ID)
	reviewJSON(t, 1, "--validate", latest.Summary.ID)

	run := restored.Summary.Verification.Checks[1].RunID
	repo.remove("review/anslag/evidence/" + run + "/manifest.sha256")
	incomplete, _ := reviewJSON(t, 0, "--base", "HEAD")
	if c := incomplete.Summary.Verification.Checks[1]; c.Integrity != "unavailable" || c.Complete {
		t.Fatalf("unpublished evidence was not disclosed: %+v", c)
	}
	reviewJSON(t, 0, "--validate", incomplete.Summary.ID)
	reviewJSON(t, 1, "--validate", restored.Summary.ID)
}

func TestReviewAuthorisationAndAssignmentContainment(t *testing.T) {
	repo := evidenceFixture(t, "", fixtureCheck(t, "check", "record", "check"))
	store, err := project.UserStore(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Revoke(repo.root); err != nil {
		t.Fatal(err)
	}
	reviewJSON(t, 2, "--base", "HEAD", "--verify")
	reviewJSON(t, 0, "--base", "HEAD")
	assertAbsent(t, repo.root, "sequence")
	for _, params := range [][]string{
		{"--show", "x", "--verify"},
		{"--base", "HEAD", "--validate", "x"},
		{"--base", "HEAD", "--id", "review-reserved"},
		{"--base", "HEAD", "--assignment", "../escape"},
		{"--base", "HEAD", "--assignment", "tracked", "--assignment", "tracked"},
		{"--base", "HEAD", "--assignment", ".git/config"},
	} {
		reviewJSON(t, 2, params...)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(t.TempDir(), filepath.Join(repo.root, "external")); err != nil {
			t.Fatal(err)
		}
		reviewJSON(t, 2, "--base", "HEAD", "--assignment", "external/file")
	}
	authorizeFixture(t, repo)
	reviewJSON(t, 2, "--base", "nonexistent", "--verify")
	assertAbsent(t, repo.root, "sequence")
}

func TestReviewPublicationConcurrencyAndDamagedAuthority(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("tracked", "baseline\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "baseline")
	start := make(chan struct{})
	type outcome struct {
		code int
		out  string
	}
	var group sync.WaitGroup
	results := make(chan outcome, 4)
	for range cap(results) {
		group.Go(func() {
			<-start
			code, out, stderr := invoke("review", "--base", "HEAD", "--id", "series")
			results <- outcome{code, out + stderr}
		})
	}
	close(start)
	group.Wait()
	close(results)
	count := 0
	for r := range results {
		if r.code == 0 {
			count++
		} else if r.code != 1 || !strings.Contains(r.out, "storage is busy") {
			t.Fatalf("unexpected concurrent result: %+v", r)
		}
	}
	latest, _ := reviewJSON(t, 0, "--validate", "series")
	if count == 0 || *latest.Summary.Revision != count-1 {
		t.Fatalf("invalid concurrent allocation: %d publications, %+v", count, latest)
	}
	const registry = "review/anslag/reviews/series.json"
	original := readFixtureFile(t, repo.root, registry)
	repo.write(registry, strings.Replace(original, `"schema_version": 1`, `"schema_version": 1, "schema_version": 1`, 1))
	reviewJSON(t, 1, "--show", "series")
	reviewJSON(t, 0, "--show", latest.Summary.ID)
	reviewJSON(t, 0, "--validate", latest.Summary.ID)
	reviewJSON(t, 1, "--base", "HEAD", "--id", "series")
	repo.remove(registry)
	replacedBase := repo.run("rev-parse", "HEAD")
	repo.write("later", "later baseline\n")
	repo.run("add", "later")
	repo.run("commit", "-qm", "move baseline")
	if _, out := reviewJSON(t, 1, "--base", "main", "--id", "series"); !strings.Contains(out, "series authority is missing") {
		t.Fatalf("missing authority not disclosed: %s", out)
	}
	reviewJSON(t, 1, "--base", "HEAD", "--id", "other") // The store is not known to be empty.
	reviewJSON(t, 0, "--show", latest.Summary.ID)
	assertAbsent(t, repo.root, registry)
	empty := []byte(`{"schema_version":1,"series":{}}`)
	repo.write(registry, fmt.Sprintf(`{"registry":%s,"sha256":"%x"}`, empty, sha256.Sum256(empty)))
	reviewJSON(t, 1, "--base", "HEAD", "--id", "series") // A dropped entry cannot silently reset the series.
	repo.write(registry, original)
	reviewJSON(t, 2, "--base", "main", "--id", "series")
	next, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "series")
	if *next.Summary.Revision != count || next.Summary.ID == latest.Summary.ID || next.Summary.Baseline != replacedBase {
		t.Fatalf("bad revision after rejected publications: %+v", next)
	}
}

func TestReviewChecksummedAmbiguityAndUnavailableBaseline(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("tracked", "baseline\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "baseline")
	base := repo.run("rev-parse", "HEAD")
	original, _ := reviewJSON(t, 0, "--base", base)
	manifest := readFixtureFile(t, repo.root, original.Material+"manifest.json")
	body := strings.Replace(manifest, `"schema_version": 2`, `"schema_version": 2, "schema_version": 2`, 1)
	repo.write(original.Material+"manifest.json", body)
	repo.write(original.Material+"manifest.sha256", fmt.Sprintf("%x\n", sha256.Sum256([]byte(body))))
	reviewJSON(t, 1, "--show", original.Summary.ID)
	repo.write(original.Material+"manifest.json", manifest)
	repo.write(original.Material+"manifest.sha256", fmt.Sprintf("%x\n", sha256.Sum256([]byte(manifest))))
	reviewJSON(t, 0, "--validate", original.Summary.ID)
	repo.remove(".git/objects/" + base[:2] + "/" + base[2:])
	reviewJSON(t, 0, "--show", original.Summary.ID)
	reviewJSON(t, 1, "--validate", original.Summary.ID)
}

func TestReviewCurrentEvidenceLockAndStaleResults(t *testing.T) {
	repo := evidenceFixture(t, "", fixtureCheck(t, "check", "pass"))
	verifyEvidence(t)
	root, err := os.OpenRoot(filepath.Join(repo.root, "review", "anslag", "evidence"))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := localstore.Lock(root, ".run.lock", true)
	if err != nil {
		t.Fatal(err)
	}
	unknown, _ := reviewJSON(t, 0, "--base", "HEAD")
	lock.Close()
	if unknown.Summary.Verification.State != "unknown" {
		t.Fatalf("current evidence inspected under a writer lock: %+v", unknown)
	}
	repo.write("tracked", "changed since verification\n")
	stale, _ := reviewJSON(t, 0, "--base", "HEAD")
	if stale.Summary.Verification.Checks[0].Applicability != "stale" {
		t.Fatalf("stale evidence appeared applicable: %+v", stale)
	}
	if got := verificationJSON(t, context.Background(), 0, "--force"); got.Counts.Executed != 1 {
		t.Fatalf("fixture verification did not execute: %+v", got)
	}
	reviewJSON(t, 0, "--validate", stale.Summary.ID)
}

func TestReviewExplicitDivergedBaselineAndProtectedDiff(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("tracked", "before\n")
	repo.write(".gitattributes", "tracked diff=external\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "root")
	repo.run("switch", "-qc", "baseline")
	repo.write("baseline-only", "only in the supplied baseline\n")
	repo.run("add", "baseline-only")
	repo.run("commit", "-qm", "diverged baseline")
	base := repo.run("rev-parse", "HEAD")
	repo.run("switch", "-q", "main")
	repo.write("committed", "only in the candidate\n")
	repo.run("add", "committed")
	repo.run("commit", "-qm", "diverged candidate")
	repo.write(".git/probe", "#!/bin/sh\nprintf ran > .git/ran-helper\nexit 1\n")
	repo.run("config", "diff.external.command", "./.git/probe")
	repo.run("config", "diff.external.textconv", "./.git/probe")
	repo.run("config", "core.fsmonitor", "./.git/probe")
	repo.run("config", "diff.external", "./.git/probe")
	name := filepath.Join(repo.root, "tracked")
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	repo.write("tracked", "after!\n")
	if err := os.Chtimes(name, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	data, _ := reviewJSON(t, 0, "--base", "baseline", "--verbose")
	patch := readFixtureFile(t, repo.root, data.Material+"complete.diff")
	if data.Manifest.Baseline != base || !strings.Contains(patch, "-only in the supplied baseline") ||
		!strings.Contains(patch, "+only in the candidate") || !strings.Contains(patch, "+after!") {
		t.Fatalf("comparison lost the provided baseline or actual file bytes:\n%s", patch)
	}
	reviewJSON(t, 0, "--validate", data.Manifest.ID)
	repo.write(".git/info/attributes", "tracked filter=inapplicable\n")
	repo.run("config", "filter.inapplicable.required", "true")
	repo.run("config", "filter.inapplicable.clean", "./.git/probe")
	if _, out := reviewJSON(t, 1, "--base", "baseline"); !strings.Contains(out, "without a Git filter") {
		t.Fatalf("active filter was not rejected: %s", out)
	}
	assertNoMarkers(t, repo.root, "helper")
}

func TestReviewIgnoredReplacementAfterStagedDeletion(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
	repo.write(".git/info/exclude", "/tracked\n")
	repo.run("rm", "--cached", "tracked")
	firstRun := verifyEvidence(t)
	first, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "replacement", "--verbose")
	patch := readFixtureFile(t, repo.root, first.Material+"complete.diff")
	if first.Manifest.Complete.Files != 1 || !strings.Contains(patch, "--- a/tracked\n+++ /dev/null") {
		t.Fatalf("identical ignored replacement hid staged deletion:\n%s", patch)
	}
	if result := first.Manifest.Verification.Checks[0]; result.Applicability != "applicable" || result.RunID != firstRun.RunID {
		t.Fatalf("unchanged evidence did not apply: %+v", result)
	}
	if reused := verifyEvidence(t); reused.Counts.Reused != 1 {
		t.Fatalf("review preparation changed verification identity: %+v", reused)
	}
	const secret = "ignored-local-replacement-unique\n"
	repo.write("tracked", secret)
	statusEvidence(t, "STALE")
	reviewJSON(t, 1, "--validate", first.Manifest.ID)
	second, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "replacement", "--verbose")
	full := readFixtureFile(t, repo.root, second.Material+"complete.diff")
	increment := readFixtureFile(t, repo.root, second.Material+"incremental.diff")
	if full != patch || increment != "" || second.Manifest.CandidateTree != first.Manifest.CandidateTree ||
		second.Manifest.WorkingTree == first.Manifest.WorkingTree || second.Manifest.Verification.Checks[0].Applicability != "stale" {
		t.Fatalf("wrong candidate or evidence for changed ignored replacement:\n%s\n%s\n%+v", full, increment, second.Manifest)
	}
	reviewJSON(t, 0, "--validate", second.Manifest.ID)
	if fresh := verifyEvidence(t); fresh.Counts.Executed != 1 {
		t.Fatalf("changed ignored replacement incorrectly reused verification: %+v", fresh)
	}
	repo.write(".git/info/exclude", "")
	visible, _ := reviewJSON(t, 0, "--base", "HEAD")
	if got := readFixtureFile(t, repo.root, visible.Material+"complete.diff"); !strings.Contains(got, "+"+secret) {
		t.Fatalf("non-ignored replacement should appear in the candidate:\n%s", got)
	}
	repo.write(".git/info/exclude", "/tracked\n")
	repo.run("add", "-f", "tracked")
	staged, _ := reviewJSON(t, 0, "--base", "HEAD")
	if got := readFixtureFile(t, repo.root, staged.Material+"complete.diff"); !strings.Contains(got, "+"+secret) {
		t.Fatalf("indexed path should remain visible despite ignore rules:\n%s", got)
	}
}

func TestReviewRegistryInterruptedPublication(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("data", "baseline\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "baseline")
	first, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "series")
	root := filepath.Join(repo.root, "review", "anslag", "reviews")
	toPending := func(id string) {
		t.Helper()
		if err := os.Rename(filepath.Join(root, id), filepath.Join(root, ".pending-"+id)); err != nil {
			t.Fatal(err)
		}
	}
	toPending(first.Summary.ID) // Simulate interruption after the commit point.
	reviewJSON(t, 0, "--validate", first.Summary.ID)
	seen, _ := reviewJSON(t, 0, "--show", "series")
	if seen.Summary.ID != first.Summary.ID {
		t.Fatal("registered pending delivery was not published")
	}
	next, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "series")
	if *next.Summary.Revision != 1 {
		t.Fatal("registered pending delivery did not reserve its revision")
	}
	reviewJSON(t, 0, "--validate", next.Summary.ID)
	reviewJSON(t, 0, "--show", first.Summary.ID)
	toPending(next.Summary.ID)
	repo.remove("review/anslag/reviews/revisions-series/R1.json")
	reviewJSON(t, 1, "--show", next.Summary.ID)
	reviewJSON(t, 1, "--show", "series")
	retried, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "series")
	if *retried.Summary.Revision != 2 {
		t.Fatal("retry replaced the registered revision instead of completing it")
	}
	reviewJSON(t, 0, "--validate", next.Summary.ID)

	// Rewind only this isolated fixture to the point just before committing
	// another series' first delivery, retaining its fully staged directory.
	const registryName = "review/anslag/reviews/series.json"
	original := readFixtureFile(t, repo.root, registryName)
	unpublished, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "new")
	toPending(unpublished.Summary.ID)
	repo.remove("review/anslag/reviews/revisions-new/R0.json")
	repo.remove("review/anslag/reviews/revisions-new")
	repo.write(registryName, original)
	reviewJSON(t, 1, "--show", unpublished.Summary.ID)
	reviewJSON(t, 1, "--show", "new")
	again, _ := reviewJSON(t, 0, "--base", "HEAD", "--id", "new")
	if *again.Summary.Revision != 0 || again.Summary.ID == unpublished.Summary.ID {
		t.Fatalf("unpublished directory consumed a revision: %+v", again.Summary)
	}
	reviewJSON(t, 1, "--show", unpublished.Summary.ID)
}

func TestReviewRegistryRollbackCannotReuseRevision(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("data", "baseline\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "baseline")
	first, _ := reviewJSON(t, 0, "--base", "main", "--id", "series")
	const registry = "review/anslag/reviews/series.json"
	backup := readFixtureFile(t, repo.root, registry)
	repo.write("data", "first candidate\n")
	second, _ := reviewJSON(t, 0, "--base", "main", "--id", "series")
	upToDate := readFixtureFile(t, repo.root, registry)
	const slot = "review/anslag/reviews/revisions-series/R1.json"
	reservation := readFixtureFile(t, repo.root, slot)
	repo.write(registry, backup)
	for _, args := range [][]string{{"--show", "series"}, {"--validate", "series"}, {"--base", "main", "--id", "series"}} {
		if _, out := reviewJSON(t, 1, args...); !strings.Contains(out, "registry is behind an existing reservation") {
			t.Fatalf("rolled-back registry accepted for %v: %s", args, out)
		}
	}
	reviewJSON(t, 0, "--show", first.Summary.ID)
	reviewJSON(t, 0, "--validate", second.Summary.ID)
	if readFixtureFile(t, repo.root, registry) != backup || readFixtureFile(t, repo.root, slot) != reservation {
		t.Fatal("rejected publication modified authority")
	}
	repo.write(registry, upToDate)
	repo.remove(slot)
	reviewJSON(t, 1, "--show", "series")
	reviewJSON(t, 1, "--base", "main", "--id", "series")
	reviewJSON(t, 0, "--validate", second.Summary.ID)
	repo.write(slot, reservation)
	third, _ := reviewJSON(t, 0, "--base", "main", "--id", "series")
	if *third.Summary.Revision != 2 || third.Summary.Baseline != first.Summary.Baseline {
		t.Fatalf("unexpected revision after restoring registry: %+v", third.Summary)
	}
}

func TestReviewRejectsSymlinkParentForIndexedAndDeletedPaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require privileges on Windows")
	}
	for _, stagedDeletion := range []bool{false, true} {
		t.Run(fmt.Sprintf("staged-deletion=%t", stagedDeletion), func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			repo.write("parent/nested/data", "baseline\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "baseline")
			if stagedDeletion {
				repo.run("rm", "-r", "--cached", "parent")
			}
			if err := os.Rename(filepath.Join(repo.root, "parent"), filepath.Join(repo.root, "target")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("target", filepath.Join(repo.root, "parent")); err != nil {
				t.Fatal(err)
			}
			repo.write(".git/info/exclude", "/parent\n/target/\n")
			if _, out := reviewJSON(t, 1, "--base", "HEAD"); !strings.Contains(out, "a Git path has a symbolic link as a parent") {
				t.Fatalf("review accepted a symlink ancestor: %s", out)
			}
			repo.remove("parent")
			reviewJSON(t, 0, "--base", "HEAD") // Missing parents are still ordinary deletions.
		})
	}
}

func TestReviewReconstructedChangeInventory(t *testing.T) {
	for _, named := range []bool{false, true} {
		t.Run(fmt.Sprintf("named=%t", named), func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			repo.write("removed", "remove\n")
			repo.run("add", ".")
			repo.run("commit", "-qm", "baseline")
			repo.remove("removed")
			repo.write("new", "new\n")
			flags := []string{"--base", "HEAD", "--verbose"}
			if named {
				flags = append(flags, "--id", "series")
			}
			data, _ := reviewJSON(t, 0, flags...)
			var changes review.Changes
			original := readFixtureFile(t, repo.root, data.Material+"changes.json")
			if err := json.Unmarshal([]byte(original), &changes); err != nil {
				t.Fatal(err)
			}
			if len(changes.Complete) != 2 || changes.Complete[0].Classification != "added" ||
				changes.Complete[1].Classification != "deleted" {
				t.Fatalf("unexpected classifications: %+v", changes.Complete)
			}
			reviewJSON(t, 0, "--validate", data.Manifest.ID)
			for _, variant := range []string{"path", "classification", "statistics"} {
				copy := review.Changes{Complete: slices.Clone(changes.Complete)}
				switch variant {
				case "path":
					copy.Complete[0].Path = "fabricated"
				case "classification":
					copy.Complete[0].Classification = "modified"
				case "statistics":
					copy.Complete[0].Added, copy.Complete[1].Added = copy.Complete[1].Added, copy.Complete[0].Added
				}
				rewriteReviewInventory(t, repo, data, copy)
				if _, out := reviewJSON(t, 1, "--validate", data.Manifest.ID); !strings.Contains(out, "inventory does not match reconstructed Git changes for complete.diff") {
					t.Fatalf("%s missed by semantic validation: %s", variant, out)
				}
				if _, out := reviewJSON(t, 1, "--show", data.Manifest.ID, "--verbose"); !strings.Contains(out, "inventory does not match reconstructed Git changes for complete.diff") {
					t.Fatalf("%s displayed in the verbose historical inventory: %s", variant, out)
				}
				if named {
					if _, out := reviewJSON(t, 1, "--validate", "series"); !strings.Contains(out, "inventory does not match reconstructed Git changes for complete.diff") {
						t.Fatalf("%s missed through series lookup: %s", variant, out)
					}
				}
			}
			rewriteReviewInventory(t, repo, data, changes)
			reviewJSON(t, 0, "--validate", data.Manifest.ID)
			if named {
				repo.write("new", "updated\n")
				next, _ := reviewJSON(t, 0, flags...)
				var revised review.Changes
				if err := json.Unmarshal([]byte(readFixtureFile(t, repo.root, next.Material+"changes.json")), &revised); err != nil {
					t.Fatal(err)
				}
				(*revised.Incremental)[0].Path = "fabricated_increment"
				rewriteReviewInventory(t, repo, next, revised)
				if _, out := reviewJSON(t, 1, "--validate", next.Manifest.ID); !strings.Contains(out, "inventory does not match reconstructed Git changes for incremental.diff") {
					t.Fatalf("incremental inventory accepted: %s", out)
				}
			}
		})
	}
}

func rewriteReviewInventory(t *testing.T, repo fixture, data reviewResponse, changes review.Changes) {
	t.Helper()
	marshal := func(value any) []byte {
		t.Helper()
		body, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return append(body, '\n')
	}
	m := *data.Manifest
	m.Artifacts = slices.Clone(m.Artifacts)
	body := marshal(changes)
	m.Artifacts[1].Size, m.Artifacts[1].Checksum = int64(len(body)), fmt.Sprintf("%x", sha256.Sum256(body))
	manifest := marshal(m)
	repo.write(data.Material+"changes.json", string(body))
	repo.write(data.Material+"manifest.json", string(manifest))
	marker := data.Material + "manifest.sha256"
	prior := strings.TrimSpace(readFixtureFile(t, repo.root, marker))
	sum := fmt.Sprintf("%x", sha256.Sum256(manifest))
	repo.write(marker, sum+"\n")
	if m.Series != "" {
		const name = "review/anslag/reviews/series.json"
		var current struct {
			Registry json.RawMessage `json:"registry"`
			Checksum string          `json:"sha256"`
		}
		if err := json.Unmarshal([]byte(readFixtureFile(t, repo.root, name)), &current); err != nil {
			t.Fatal(err)
		}
		var canonical bytes.Buffer
		if err := json.Compact(&canonical, current.Registry); err != nil {
			t.Fatal(err)
		}
		if bytes.Count(canonical.Bytes(), []byte(prior)) != 1 {
			t.Fatal("expected registry to pin the rewritten latest delivery")
		}
		current.Registry = bytes.Replace(canonical.Bytes(), []byte(prior), []byte(sum), 1)
		current.Checksum = fmt.Sprintf("%x", sha256.Sum256(current.Registry))
		repo.write(name, string(marshal(current)))
		// In this fixture, forge all authority checks so named validation
		// reaches the independent semantic check too.
		slot := fmt.Sprintf("review/anslag/reviews/revisions-%s/R%d.json", strings.ToLower(m.Series), *m.Revision)
		oldSlot := readFixtureFile(t, repo.root, slot)
		repo.write(slot, strings.Replace(oldSlot, prior, sum, 1))
	}
}
