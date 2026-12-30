package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/project"
	"github.com/smedje-online/anslag/internal/verification"
)

func evidenceFixture(t *testing.T, inputs string, checks ...project.Check) fixture {
	t.Helper()
	repo := gitFixture(t)
	repo.init()
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	repo.write(".gitignore", "/review/\n/sequence\n/.input\n/.outcome\n/.tool-cache\n")
	repo.write("tracked", "state A\n")
	cfg := setChecks(t, repo, checks...)
	if inputs != "" {
		repo.write("anslag.yaml", `{"inputs":`+inputs+`,`+strings.TrimPrefix(cfg, "{"))
	}
	repo.run("add", ".")
	repo.run("commit", "-qm", "Evidence fixture")
	authorizeFixture(t, repo)
	return repo
}

func authorizeFixture(t *testing.T, repo fixture) {
	t.Helper()
	cfg, err := project.Load(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	store, err := project.UserStore(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Authorise(repo.root, cfg.Checksum); err != nil {
		t.Fatal(err)
	}
}

func optIn(check project.Check) project.Check {
	check.Reuse = true
	return check
}

func verifyEvidence(t *testing.T, flags ...string) verification.Report {
	t.Helper()
	return verificationJSON(t, context.Background(), 0, flags...)
}

func statusEvidence(t *testing.T, want string) {
	t.Helper()
	response := invokeJSON(t, 0, "status", "status", "--json", "--verbose")
	var status struct {
		Evidence struct {
			Checks []struct {
				Class string `json:"classification"`
			} `json:"checks"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(response.Data, &status); err != nil || len(status.Evidence.Checks) == 0 ||
		status.Evidence.Checks[0].Class != want {
		t.Fatalf("want %s, got %s (%v)", want, response.Data, err)
	}
}

func manifestBody(t *testing.T, repo fixture, report verification.Report) string {
	t.Helper()
	data := readFixtureFile(t, repo.root, report.EvidenceDirectory+"/manifest.json")
	sum := readFixtureFile(t, repo.root, report.EvidenceDirectory+"/manifest.sha256")
	if sum != fmt.Sprintf("%x\n", sha256.Sum256([]byte(data))) {
		t.Fatalf("manifest checksum mismatch for %s", report.RunID)
	}
	return data
}

func TestEvidenceReuseDirectReferencesAndReporting(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "cacheable", "cached-record")), fixtureCheck(t, "always", "record", "always"))
	statusEvidence(t, "MISSING")
	assertAbsent(t, repo.root, "review")
	assertAbsent(t, repo.root, "sequence")
	first := verifyEvidence(t)
	original := manifestBody(t, repo, first)
	if first.Counts.Executed != 2 || first.Counts.Reused != 0 ||
		!strings.Contains(original, `"schema_version": 1`) ||
		!strings.Contains(original, `"reuse_eligible": true`) ||
		!strings.Contains(original, `"configuration_sha256":`) {
		t.Fatalf("unexpected first report or manifest: %+v\n%s", first, original)
	}
	statusEvidence(t, "REUSABLE")
	if got := strings.Count(readFixtureFile(t, repo.root, "sequence"), "\n"); got != 2 {
		t.Fatalf("status executed a command: %d markers", got)
	}
	code, compact, stderr := invoke("status")
	if code != 0 || stderr != "" || !strings.Contains(compact, "1/2 reusable") || strings.Contains(compact, "DISABLED") {
		t.Fatalf("unexpected compact status: %d %q %q", code, compact, stderr)
	}
	code, verbose, stderr := invoke("status", "--verbose")
	if code != 0 || stderr != "" || !strings.Contains(verbose, "REUSABLE") || !strings.Contains(verbose, "DISABLED") {
		t.Fatalf("unexpected verbose status: %d %q %q", code, verbose, stderr)
	}
	mixed := verifyEvidence(t, "--verbose")
	allReused := verifyEvidence(t, "--only=cacheable")
	for _, report := range []verification.Report{mixed, allReused} {
		reused := report.Results[0]
		if report.RunID == first.RunID || reused.Execution != "reused" || reused.SourceRunID != first.RunID ||
			!reused.EvidenceComplete || reused.DurationMS != first.Results[0].DurationMS || report.ReusedRuntimeMS != reused.DurationMS ||
			reused.StdoutLog != first.Results[0].StdoutLog || !strings.Contains(manifestBody(t, repo, report), first.RunID) {
			t.Fatalf("invalid reuse report: %+v", report)
		}
		assertAbsent(t, repo.root, report.EvidenceDirectory+"/"+reused.StdoutLog)
	}
	if mixed.Counts.Reused != 1 || mixed.Counts.Executed != 1 || allReused.Counts.Executed != 0 ||
		mixed.Results[0].Decision == nil || mixed.Results[0].Decision.SourceRunID != first.RunID ||
		allReused.Results[0].Decision != nil || allReused.Results[0].Details != nil {
		t.Fatalf("unexpected mixed or wholly reused report: %+v %+v", mixed, allReused)
	}
	code, output, stderr := invoke("verify", "--only", "cacheable", "--verbose")
	if code != 0 || stderr != "" || !strings.Contains(output, "PASS       reused") ||
		!strings.Contains(output, first.RunID) || !strings.Contains(output, "Reused runtime") {
		t.Fatalf("unexpected verbose verification: %d %q %q", code, output, stderr)
	}
	if got := strings.Count(readFixtureFile(t, repo.root, "sequence"), "\n"); got != 3 {
		t.Fatalf("reuse unexpectedly executed a command: %d markers", got)
	}
	forced := verifyEvidence(t, "--only", "cacheable", "--force", "--verbose")
	markers := readFixtureFile(t, repo.root, "sequence")
	if forced.Counts.Executed != 1 || forced.Results[0].Decision.Class != "FORCED" ||
		strings.Count(markers, "tool cache miss") != 1 || strings.Count(markers, "tool cache hit") != 1 ||
		manifestBody(t, repo, first) != original {
		t.Fatalf("force did not preserve the underlying cache or history: %+v %q", forced, markers)
	}
}

func TestEvidenceOnlyLatestActualExecutionCanQualify(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
	a := verifyEvidence(t)
	repo.write("tracked", "state B\n")
	statusEvidence(t, "STALE")
	verifyEvidence(t)
	repo.write("tracked", "state A\n")
	statusEvidence(t, "STALE")
	fresh := verifyEvidence(t)
	if fresh.Counts.Executed != 1 || fresh.RunID == a.RunID {
		t.Fatalf("reused an older execution after returning to state A: %+v", fresh)
	}
	if report := verifyEvidence(t); report.Results[0].SourceRunID != fresh.RunID {
		t.Fatalf("did not reuse the fresh execution in state A: %+v", report)
	}
	repo.write(".outcome", "fail")
	failed := verificationJSON(t, context.Background(), 1, "--force")
	if failed.Results[0].Outcome != verification.Fail || !failed.Results[0].EvidenceComplete ||
		!strings.Contains(manifestBody(t, repo, failed), `"outcome": "FAIL"`) {
		t.Fatalf("failure was not retained as complete history: %+v", failed)
	}
	statusEvidence(t, "FAILED")
	repo.remove(".outcome")
	if recovered := verifyEvidence(t); recovered.Counts.Executed != 1 {
		t.Fatalf("older PASS hid a newer FAIL: %+v", recovered)
	}
	repo.write("tracked", "state B\n")
	if report := verifyEvidence(t); report.Counts.Executed != 1 {
		t.Fatalf("returned to obsolete state B evidence: %+v", report)
	}
}

func TestEvidenceDamageNeverFallsBack(t *testing.T) {
	for _, test := range []struct {
		name, class, warning string
		damage               func(*testing.T, fixture, verification.Report)
	}{
		{"manifest", "INVALID", "EVIDENCE_INTEGRITY_INVALID", func(t *testing.T, repo fixture, report verification.Report) {
			repo.write(report.EvidenceDirectory+"/manifest.json", manifestBody(t, repo, report)+" ")
		}},
		{"log contents", "INVALID", "EVIDENCE_INTEGRITY_INVALID", func(t *testing.T, repo fixture, report verification.Report) {
			name := report.EvidenceDirectory + "/" + report.Results[0].StdoutLog
			repo.write(name, strings.Repeat("x", len(readFixtureFile(t, repo.root, name))))
		}},
		{"log size", "INVALID", "EVIDENCE_INTEGRITY_INVALID", func(t *testing.T, repo fixture, report verification.Report) {
			repo.write(report.EvidenceDirectory+"/"+report.Results[0].StdoutLog, "")
		}},
		{"missing log", "INVALID", "EVIDENCE_SOURCE_MISSING", func(t *testing.T, repo fixture, report verification.Report) {
			repo.remove(report.EvidenceDirectory + "/" + report.Results[0].StdoutLog)
		}},
		{"interrupted publication", "INCOMPLETE", "EVIDENCE_PUBLICATION_INCOMPLETE", func(t *testing.T, repo fixture, report verification.Report) {
			repo.remove(report.EvidenceDirectory + "/manifest.sha256")
			repo.write(report.EvidenceDirectory+"/manifest.sha256.pending", "incomplete")
		}},
		{"escaping reference", "INVALID", "EVIDENCE_SEMANTIC_INVALID", func(t *testing.T, repo fixture, report verification.Report) {
			body := manifestBody(t, repo, report)
			body = strings.ReplaceAll(body, report.Results[0].StdoutLog, "../../outside")
			repo.write(report.EvidenceDirectory+"/manifest.json", body)
			repo.write(report.EvidenceDirectory+"/manifest.sha256", fmt.Sprintf("%x\n", sha256.Sum256([]byte(body))))
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")))
			older := verifyEvidence(t)
			newer := verifyEvidence(t, "--force")
			test.damage(t, repo, newer)
			statusEvidence(t, test.class)
			before := readFixtureFile(t, repo.root, newer.EvidenceDirectory+"/manifest.json")
			recovered := verifyEvidence(t)
			result := recovered.Results[0]
			if recovered.RunID == older.RunID || recovered.RunID == newer.RunID ||
				result.Execution != "executed" || !hasWarning(result.Warnings, test.warning) ||
				readFixtureFile(t, repo.root, newer.EvidenceDirectory+"/manifest.json") != before {
				t.Fatalf("damaged history was reused, overwritten, or not diagnosed: %+v", recovered)
			}
			if final := verifyEvidence(t); final.Results[0].SourceRunID != recovered.RunID {
				t.Fatalf("new execution did not restore reuse: %+v", final)
			}
		})
	}
}

func TestEvidenceMissingOriginalOfReusedRun(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")))
	original := verifyEvidence(t)
	reused := verifyEvidence(t)
	if reused.Results[0].SourceRunID != original.RunID {
		t.Fatalf("fixture did not reuse: %+v", reused)
	}
	if err := os.Rename(filepath.Join(repo.root, original.EvidenceDirectory), filepath.Join(t.TempDir(), "original")); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "INVALID")
	recovered := verifyEvidence(t)
	if recovered.Counts.Executed != 1 || !hasWarning(recovered.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") {
		t.Fatalf("missing source was not diagnosed: %+v", recovered)
	}
}

func TestEvidenceOriginalMustSurviveOtherChecks(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "cacheable", "pass")),
		fixtureCheck(t, "deletes-log", "remove-source-log"))
	origin := verifyEvidence(t, "--only=cacheable")
	report := verificationJSON(t, context.Background(), 1)
	reused := report.Results[0]
	if reused.SourceRunID != origin.RunID || reused.Outcome != verification.Error || reused.EvidenceComplete ||
		!hasWarning(reused.Warnings, "EVIDENCE_SOURCE_MISSING") || report.Results[1].Outcome != verification.Pass {
		t.Fatalf("treated a log removed during verification as usable: %+v", report)
	}
	assertAbsent(t, repo.root, origin.EvidenceDirectory+"/cacheable.stdout.log")
}

func TestEvidenceMissingCurrentDoesNotReconstructHistory(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")))
	first := verifyEvidence(t)
	repo.remove("review/anslag/current.json")
	old := time.Now().Add(-time.Hour)
	id := old.UTC().Format("20060102T150405Z") + "-aaaaaaaaaaaaaaaaaaaaaaaaaa"
	repo.write("review/anslag/evidence/"+id+"/check.stderr.log", "previous version had no manifest")
	if err := os.Chtimes(filepath.Join(repo.root, "review", "anslag", "evidence", id), old, old); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "MISSING")
	recovered := verifyEvidence(t)
	if recovered.Counts.Executed != 1 || recovered.RunID == first.RunID {
		t.Fatalf("reconstructed evidence from history: %+v", recovered)
	}
	if next := verifyEvidence(t); next.Results[0].SourceRunID != recovered.RunID {
		t.Fatalf("legacy history affected a freshly established reference: %+v", next)
	}
}

func TestEvidenceSerializesConcurrentWriters(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-wait")), optIn(fixtureCheck(t, "other", "pass")))
	original := verifyEvidence(t)
	repo.write(".outcome", "wait")
	ctx, cancel := context.WithCancel(context.Background())
	var output, diagnostics bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"verify", "--json", "--only=check", "--force"}, nil, &output, &diagnostics, false)
	}()
	defer func() {
		cancel()
		if code := <-done; code != 1 {
			t.Errorf("cancelled verification returned %d: %s %s", code, &output, &diagnostics)
		}
		refs := currentFixture(t, repo)
		if refs["check"] == original.RunID || refs["other"] != original.RunID {
			t.Errorf("cancellation exposed an old reference or changed an unaffected one: %v", refs)
		}
		statusEvidence(t, "FAILED")
	}()
	for deadline := time.Now().Add(4 * time.Second); ; {
		if _, err := os.Stat(filepath.Join(repo.root, ".input")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first verification did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	refs := currentFixture(t, repo)
	if refs["check"] != "" || refs["other"] != original.RunID {
		t.Fatalf("actual execution started before its old reference was invalidated: %v", refs)
	}
	rejected := verificationJSON(t, context.Background(), 3, "--force")
	if rejected.RunID != "" {
		t.Fatalf("a concurrent writer created a run: %+v", rejected)
	}
	statusEvidence(t, "UNKNOWN")
}

func TestEvidenceDeclaredInputsAndAuthorisation(t *testing.T) {
	const name = "ANSLAG_TEST_DECLARED"
	const secret = "private-low-entropy-test-value"
	repo := evidenceFixture(t, `{"files":[".input"],"environment":["`+name+`"]}`,
		optIn(fixtureCheck(t, "check", "record", "run")))
	t.Setenv(name, secret)
	statusEvidence(t, "MISSING") // Without history, status does not evaluate the file or key.
	home, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	key := filepath.Join("anslag", "evidence.key")
	assertAbsent(t, home, key)
	repo.write(".input", "ignored state")
	first := verifyEvidence(t)
	body := manifestBody(t, repo, first)
	if strings.Contains(body, secret) || strings.Contains(body, fmt.Sprintf("%x", sha256.Sum256([]byte(secret)))) ||
		!strings.Contains(body, `"declared_values_hmac_sha256":`) {
		t.Fatalf("unsafe or missing protected fingerprint: %s", body)
	}
	if report := verifyEvidence(t); report.Counts.Reused != 1 {
		t.Fatalf("declared inputs did not allow reuse: %+v\n%s", report, body)
	}
	store, err := project.UserStore(repo.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Revoke(repo.root); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "UNKNOWN")
	if denied := verificationJSON(t, context.Background(), 2); denied.RunID != "" {
		t.Fatalf("reused earlier authorised evidence after revocation: %+v", denied)
	}
	authorizeFixture(t, repo)
	t.Setenv(name, "")
	empty := verifyEvidence(t)
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	absent := verifyEvidence(t)
	for _, report := range []verification.Report{empty, absent} {
		if report.Counts.Executed != 1 {
			t.Fatalf("environment values did not invalidate: %+v", report)
		}
	}
	t.Setenv(name, "")
	statusEvidence(t, "STALE")
	if report := verifyEvidence(t); report.Counts.Executed != 1 {
		t.Fatalf("absent and empty values were not distinguished, or old evidence was reused: %+v", report)
	}
	repo.write(".input", "changed ignored state")
	if report := verifyEvidence(t); report.Counts.Executed != 1 {
		t.Fatalf("declared ignored file did not invalidate: %+v", report)
	}
	if err := os.Remove(filepath.Join(home, key)); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "UNKNOWN")
	assertAbsent(t, home, key)
	if report := verifyEvidence(t); report.Counts.Executed != 1 {
		t.Fatalf("missing key did not invalidate: %+v", report)
	}
	repo.remove(".input")
	missing := verifyEvidence(t)
	if missing.Counts.Executed != 1 || !hasWarning(missing.Warnings, "DECLARED_FILE_UNAVAILABLE") {
		t.Fatalf("missing declared file was not diagnosed: %+v", missing)
	}
	repo.write(".input", "changed ignored state")
	repo.write("anslag.yaml", "# invalidates exact-byte authorisation\n"+readFixtureFile(t, repo.root, "anslag.yaml"))
	statusEvidence(t, "UNKNOWN")
	denied := verificationJSON(t, context.Background(), 2, "--force", "--only=check")
	if denied.RunID != "" {
		t.Fatalf("missing authority created a run: %+v", denied)
	}
	authorizeFixture(t, repo)
	if report := verifyEvidence(t); report.Counts.Executed != 1 {
		t.Fatalf("changed configuration did not invalidate: %+v", report)
	}
}

func TestEvidenceStateChangesAndUnavailableInspection(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")), fixtureCheck(t, "mutates", "change-tracked"))
	original := verifyEvidence(t, "--only=check")
	report := verificationJSON(t, context.Background(), 1)
	if report.Results[0].SourceRunID != original.RunID || report.Results[0].Outcome != verification.Error ||
		report.Results[1].Outcome != verification.Pass || !hasWarning(report.Warnings, "WORKING_TREE_CHANGED") {
		t.Fatalf("mistakenly reported reuse for a changed final state: %+v", report)
	}
	report = verifyEvidence(t, "--only=mutates")
	if report.Results[0].Outcome != verification.Pass || !hasWarning(report.Warnings, "WORKING_TREE_CHANGED") {
		t.Fatalf("changed working tree altered actual execution outcome: %+v", report)
	}
	repo.run("update-index", "--assume-unchanged", "tracked")
	invokeJSON(t, 1, "status", "status", "--json")
	unavailable := verifyEvidence(t, "--only=check")
	if unavailable.Counts.Executed != 1 || !hasWarning(unavailable.Warnings, "WORKING_TREE_UNAVAILABLE") ||
		strings.Contains(manifestBody(t, repo, unavailable), `"reuse_eligible": true`) {
		t.Fatalf("unreliable inspection prevented safe execution or permitted reuse: %+v", unavailable)
	}
}

func hasWarning(warnings []verification.Warning, code string) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
