package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/verification"
)

func TestR1BTrackedStatTwinsExecuteAgain(t *testing.T) {
	for _, mode := range []string{"same-second", "trustctime-off-delayed"} {
		t.Run(mode, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "record-tracked")))
			file := filepath.Join(repo.root, "tracked")
			backdated := time.Now().Add(-time.Hour)
			touch := func() os.FileInfo {
				t.Helper()
				if err := os.Chtimes(file, backdated, backdated); err != nil {
					t.Fatal(err)
				}
				info, err := os.Stat(file)
				if err != nil {
					t.Fatal(err)
				}
				return info
			}
			touch()
			first := verifyEvidence(t)
			if cached := verifyEvidence(t); cached.Results[0].SourceRunID != first.RunID {
				t.Fatalf("touching unchanged bytes should permit reuse: %+v", cached)
			}
			if mode == "trustctime-off-delayed" {
				repo.run("config", "core.trustctime", "false")
			}
			var old, changed os.FileInfo
			for attempt := 0; ; attempt++ {
				repo.write("tracked", "state A\n")
				backdated = backdated.Add(-time.Hour)
				if mode == "same-second" {
					for time.Now().Nanosecond() > 150_000_000 {
						time.Sleep(5 * time.Millisecond)
					}
				}
				startSecond := time.Now().Unix()
				old = touch()
				repo.run("update-index", "--refresh")
				if mode == "trustctime-off-delayed" {
					time.Sleep(1100 * time.Millisecond)
				}
				repo.write("tracked", "state B\n")
				changed = touch()
				if mode != "same-second" || time.Now().Unix() == startSecond {
					break
				}
				if attempt == 4 {
					t.Fatal("could not write both versions in one clock second")
				}
			}
			if old.Size() != changed.Size() || !old.ModTime().Equal(changed.ModTime()) ||
				repo.run("hash-object", "tracked") == repo.run("rev-parse", "HEAD:tracked") {
				t.Fatal("fixture did not produce different bytes with identical size and mtime")
			}
			statusEvidence(t, "STALE")
			failed := verificationJSON(t, context.Background(), 1)
			if failed.Counts.Executed != 1 || failed.Results[0].Outcome != verification.Fail ||
				readFixtureFile(t, repo.root, "sequence") != "state A\nstate B\n" {
				t.Fatalf("same-size working tree edit did not execute again: %+v", failed)
			}
		})
	}
}

func TestR1BSourceLossBlocksOlderPass(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "cacheable", "cached-record")),
		fixtureCheck(t, "moves-source", "move-evidence-source"))
	verifyEvidence(t, "--only=cacheable")
	later := verifyEvidence(t, "--only=cacheable", "--force")
	repo.write(".outcome", later.RunID)
	broken := verificationJSON(t, context.Background(), 1)
	manifest := manifestBody(t, repo, broken)
	if broken.Results[0].Execution != "reused" || broken.Results[0].Outcome != verification.Error ||
		broken.Results[0].SourceRunID != later.RunID || !hasWarning(broken.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") {
		t.Fatalf("did not record loss of the latest source: %+v", broken)
	}
	statusEvidence(t, "INVALID")
	recovered := verifyEvidence(t, "--only=cacheable")
	if recovered.Counts.Executed != 1 || !hasWarning(recovered.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") ||
		manifestBody(t, repo, broken) != manifest {
		t.Fatalf("silently fell back or replaced historical evidence: %+v", recovered)
	}
	if next := verifyEvidence(t, "--only=cacheable"); next.Results[0].SourceRunID != recovered.RunID {
		t.Fatalf("a fresh actual execution did not supersede the failure: %+v", next)
	}
}

func manifestTimes(t *testing.T, data string) []string {
	t.Helper()
	type times struct {
		Start string `json:"started_at"`
		End   string `json:"completed_at"`
	}
	var decoded struct {
		times
		Results []times `json:"results"`
	}
	if err := json.Unmarshal([]byte(data), &decoded); err != nil || len(decoded.Results) != 1 {
		t.Fatalf("could not read execution times: %v", err)
	}
	return []string{decoded.Start, decoded.End, decoded.Results[0].Start, decoded.Results[0].End}
}

func renameRun(t *testing.T, repo fixture, report verification.Report, name string) {
	t.Helper()
	from := filepath.Join(repo.root, report.EvidenceDirectory)
	if err := os.Rename(from, filepath.Join(filepath.Dir(from), name)); err != nil {
		t.Fatal(err)
	}
}

func rewriteManifest(repo fixture, directory, body string) {
	repo.write(directory+"/manifest.json", body)
	repo.write(directory+"/manifest.sha256", fmt.Sprintf("%x\n", sha256.Sum256([]byte(body))))
}

func TestR1BManifestContradictions(t *testing.T) {
	for _, mode := range []string{"signal with success", "incomplete drain with reusable PASS", "changed command conceals FAIL"} {
		t.Run(mode, func(t *testing.T) {
			check := optIn(fixtureCheck(t, "check", "controlled-record"))
			repo := evidenceFixture(t, "", check)
			old := verifyEvidence(t)
			var report verification.Report
			if mode == "changed command conceals FAIL" {
				repo.write(".outcome", "fail")
				report = verificationJSON(t, context.Background(), 1, "--force")
				repo.remove(".outcome")
			} else {
				report = verifyEvidence(t, "--force")
			}
			body := manifestBody(t, repo, report)
			var modified string
			switch mode {
			case "signal with success":
				modified = strings.Replace(body, `"process_status": "exit status 0"`, `"process_status": "signal: killed"`, 1)
			case "incomplete drain with reusable PASS":
				modified = strings.Replace(body, `"evidence_complete": true,`,
					`"evidence_complete": true, "warnings": [{"code":"OUTPUT_DRAIN_INCOMPLETE","message":"partial drain"}],`, 1)
			case "changed command conceals FAIL":
				encoded, err := json.Marshal(check.Command)
				if err != nil {
					t.Fatal(err)
				}
				modified = strings.Replace(body, `"command": `+string(encoded), `"command": "different-command"`, 1)
			}
			if modified == body {
				t.Fatal("fixture did not modify the manifest")
			}
			rewriteManifest(repo, report.EvidenceDirectory, modified)
			statusEvidence(t, "INVALID")
			recovered := verifyEvidence(t)
			if recovered.Counts.Executed != 1 || !hasWarning(recovered.Results[0].Warnings, "EVIDENCE_SEMANTIC_INVALID") ||
				manifestBody(t, repo, old) == "" {
				t.Fatalf("a contradictory applicable manifest did not prevent reuse: %+v", recovered)
			}
		})
	}
}

func TestR1BFinalisationChecksLogBytes(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "cacheable", "pass")),
		fixtureCheck(t, "overwrites-log", "overwrite-evidence-log"))
	report := verificationJSON(t, context.Background(), 3)
	result := report.Results[0]
	if result.Outcome != verification.Pass || result.EvidenceComplete || !hasWarning(result.Warnings, "LOG_INTEGRITY_INVALID") ||
		readLog(t, repo, report, result.StdoutLog) != strings.Repeat("x", len("fixture stdout\n")) ||
		strings.Contains(manifestBody(t, repo, report), `"reuse_eligible": true`) {
		t.Fatalf("changed same-size log was not preserved as incomplete evidence: %+v", report)
	}
	statusEvidence(t, "INCOMPLETE")
}

func TestR4SupersededEvidenceCannotQualify(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")))
	prior := verifyEvidence(t)
	body := manifestBody(t, repo, prior)
	original := strings.ReplaceAll(body, "    \"working_tree_algorithm\": \"anslag-content-tree-v2\",\n", "")
	if original == body {
		t.Fatal("fixture did not find the fingerprint algorithm")
	}
	rewriteManifest(repo, prior.EvidenceDirectory, original)
	statusEvidence(t, "INVALID")
	// Historical manifests cannot become candidates even if explicitly named.
	rewriteManifest(repo, prior.EvidenceDirectory, strings.Replace(body, "  \"reference_schema_version\": 1,\n", "", 1))
	statusEvidence(t, "STALE")
	if recovered := verifyEvidence(t); recovered.Counts.Executed != 1 {
		t.Fatalf("superseded evidence was reused: %+v", recovered)
	}
}

func TestR1BInapplicableReuseIsNotADamagedSource(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")),
		fixtureCheck(t, "mutates", "change-tracked"))
	origin := verifyEvidence(t, "--only=check")
	mixed := verificationJSON(t, context.Background(), 1)
	if !hasWarning(mixed.Results[0].Warnings, "REUSE_STATE_UNCERTAIN") {
		t.Fatalf("fixture did not invalidate applicability: %+v", mixed)
	}
	repo.write("tracked", "state A\n")
	statusEvidence(t, "REUSABLE")
	if again := verifyEvidence(t, "--only=check"); again.Results[0].SourceRunID != origin.RunID {
		t.Fatalf("state change was treated as a source integrity failure: %+v", again)
	}
}
