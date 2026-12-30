package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const currentFixturePath = "review/anslag/current.json"

func currentFixture(t *testing.T, repo fixture) map[string]string {
	t.Helper()
	var current struct {
		Schema int               `json:"schema_version"`
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal([]byte(readFixtureFile(t, repo.root, currentFixturePath)), &current); err != nil ||
		current.Schema != 1 || current.Checks == nil {
		t.Fatalf("invalid fixture references: %+v (%v)", current, err)
	}
	return current.Checks
}

func TestR4InvalidCurrentReferencesDoNotFallBack(t *testing.T) {
	tests := map[string]string{
		"duplicate top-level key": `{"schema_version":1,"checks":{},"checks":{"check":%q}}`,
		"duplicate check key":     `{"schema_version":1,"checks":{"check":"missing","ch\u0065ck":%q}}`,
		"malformed":               `{"schema_version":1,"checks":{"check":%q}`,
		"unknown key":             `{"schema_version":1,"checks":{"check":%q},"extra":null}`,
		"invalid run path":        `{"schema_version":1,"checks":{"check":"../outside","other":%q}}`,
	}
	for name, format := range tests {
		t.Run(name, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
			original := verifyEvidence(t)
			repo.write(currentFixturePath, fmt.Sprintf(format, original.RunID))
			statusEvidence(t, "INVALID")
			fresh := verifyEvidence(t)
			if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, "EVIDENCE_REFERENCES_INVALID") ||
				currentFixture(t, repo)["check"] != fresh.RunID {
				t.Fatalf("invalid reference file authorised reuse: %+v", fresh)
			}
		})
	}
}

func TestR4DuplicateManifestChronologyCannotHideNewerFailure(t *testing.T) {
	for _, mode := range []string{"checksummed duplicate keys", "checksummed identical duplicate keys", "legacy-looking name", "renamed with pending checksum"} {
		t.Run(mode, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
			older := verifyEvidence(t)
			repo.write(".outcome", "fail")
			failed := verificationJSON(t, context.Background(), 1, "--force")
			repo.remove(".outcome")
			body := manifestBody(t, repo, failed)
			conflict := older
			if mode == "checksummed identical duplicate keys" {
				conflict = failed
			}
			times := manifestTimes(t, manifestBody(t, repo, conflict))
			duplicate := strings.TrimSuffix(strings.TrimSpace(body), "}") +
				fmt.Sprintf(`,"run_id":%q,"started_at":%q,"completed_at":%q}`, conflict.RunID, times[0], times[1]) + "\n"
			warning := "EVIDENCE_INTEGRITY_INVALID"
			if strings.HasPrefix(mode, "checksummed") {
				rewriteManifest(repo, failed.EvidenceDirectory, duplicate)
			} else {
				// The original reviewer did not repair the checksum.
				repo.write(failed.EvidenceDirectory+"/manifest.json", duplicate)
				name := "20000101T010000Z-" + strings.Repeat("a", 26)
				if mode == "renamed with pending checksum" {
					name = "restored"
					checksum := filepath.Join(repo.root, failed.EvidenceDirectory, "manifest.sha256")
					if err := os.Rename(checksum, checksum+".pending"); err != nil {
						t.Fatal(err)
					}
				}
				renameRun(t, repo, failed, name)
				backdated := time.Now().Add(-time.Hour)
				directory := filepath.Join(repo.root, filepath.Dir(failed.EvidenceDirectory), name)
				if err := os.Chtimes(directory, backdated, backdated); err != nil {
					t.Fatal(err)
				}
				warning = "EVIDENCE_SOURCE_MISSING"
			}
			statusEvidence(t, "INVALID")
			fresh := verifyEvidence(t)
			if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, warning) ||
				strings.Count(readFixtureFile(t, repo.root, "sequence"), "\n") != 3 {
				t.Fatalf("duplicate chronology concealed the latest failure: %+v", fresh)
			}
			if next := verifyEvidence(t); next.Results[0].SourceRunID != fresh.RunID {
				t.Fatalf("did not reuse the fresh actual execution: %+v", next)
			}
		})
	}
}

func TestR4OnlyUpdatesSelectedActualReference(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "build", "pass")), optIn(fixtureCheck(t, "test", "pass")))
	original := verifyEvidence(t)
	obsolete := verifyEvidence(t, "--only=build", "--force")
	fresh := verifyEvidence(t, "--only=build", "--force")
	// Corrupt an unrelated historical run and leave an abandoned unpublished
	// directory strictly newer than the current one. Neither is inspected.
	repo.write("review/anslag/evidence/restored/manifest.json", `{"broken`)
	repo.write("review/anslag/evidence/20990101T000000.000000000Z-"+strings.Repeat("a", 26)+"/manifest.json.pending", "{")
	repo.write(obsolete.EvidenceDirectory+"/manifest.json", "corrupted old run")
	report := verifyEvidence(t)
	if report.Counts.Reused != 2 || report.Results[0].SourceRunID != fresh.RunID ||
		report.Results[1].SourceRunID != original.RunID {
		t.Fatalf("unrelated artifacts or --only displaced valid references: %+v", report)
	}
	refs := currentFixture(t, repo)
	if refs["build"] != fresh.RunID || refs["test"] != original.RunID {
		t.Fatalf("reuse changed current references: %v", refs)
	}
}

func TestR4UnignoredCurrentDoesNotChangeWorkingTreeIdentity(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "pass")))
	repo.write(".gitignore", "")
	first := verifyEvidence(t)
	repo.write(currentFixturePath+".pending-abandoned", "{")
	if next := verifyEvidence(t); next.Results[0].SourceRunID != first.RunID {
		t.Fatalf("generated references altered the verification identity: %+v", next)
	}
}

func TestR4UnpublishedReferenceCannotExposeOlderPass(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "obstruct-reference-publication")),
		optIn(fixtureCheck(t, "other", "pass")))
	older := verifyEvidence(t)
	repo.write(".outcome", "obstruct")
	report := verificationJSON(t, context.Background(), 3, "--only=check", "--force")
	if report.Counts.Executed != 1 || report.Counts.Passed != 1 {
		t.Fatalf("fixture did not finish an actual execution before publication failed: %+v", report)
	}
	manifestBody(t, repo, report)
	repo.remove(currentFixturePath) // The directory created by the fixture.
	if err := os.Rename(filepath.Join(repo.root, currentFixturePath+".saved"), filepath.Join(repo.root, currentFixturePath)); err != nil {
		t.Fatal(err)
	}
	repo.remove(".outcome")
	refs := currentFixture(t, repo)
	if refs["check"] != "" || refs["other"] != older.RunID {
		t.Fatalf("interrupted publication did not preserve the invalidation: %v", refs)
	}
	// A staged file is never authoritative even if it contains a valid map.
	repo.write(currentFixturePath+".pending-interrupted", fmt.Sprintf(`{"schema_version":1,"checks":{"check":%q}}`, older.RunID))
	statusEvidence(t, "MISSING")
	fresh := verifyEvidence(t, "--only=check")
	if fresh.Counts.Executed != 1 || currentFixture(t, repo)["other"] != older.RunID {
		t.Fatalf("an unpublished execution or an older PASS was reused: %+v", fresh)
	}
}

func TestR4InterruptedWriterLeavesOnlyUnchangedReferences(t *testing.T) {
	check := optIn(fixtureCheck(t, "check", "controlled-wait"))
	repo := evidenceFixture(t, "", check, optIn(fixtureCheck(t, "other", "pass")))
	older := verifyEvidence(t)
	repo.write(".outcome", "wait")
	writer := exec.Command(check.Command, "anslag-test-cli", "verify", "--json", "--only=check", "--force")
	writer.Dir = repo.root
	if err := writer.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if writer.ProcessState == nil {
			_ = writer.Process.Kill()
			_ = writer.Wait()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	var pid int
	for pid <= 0 {
		data, err := os.ReadFile(filepath.Join(repo.root, ".input"))
		if err == nil {
			pid, _ = strconv.Atoi(string(data))
		}
		if time.Now().After(deadline) {
			t.Fatal("writer did not start its command")
		}
		time.Sleep(5 * time.Millisecond)
	}
	command, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	defer command.Release()
	defer command.Kill()
	if err := writer.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Wait(); err == nil {
		t.Fatal("interrupted writer unexpectedly succeeded")
	}
	if err := command.Kill(); err != nil {
		t.Fatal(err)
	}

	refs := currentFixture(t, repo)
	if refs["check"] != "" || refs["other"] != older.RunID {
		t.Fatalf("interrupted execution exposed a previous reference or displaced a different check: %v", refs)
	}
	repo.remove(".outcome")
	statusEvidence(t, "MISSING")
	fresh := verifyEvidence(t, "--only=check")
	if fresh.Counts.Executed != 1 || currentFixture(t, repo)["other"] != older.RunID {
		t.Fatalf("interrupted history affected an unaffected reference: %+v", fresh)
	}
}
