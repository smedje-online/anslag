package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/verification"
)

func TestR2InapplicableReferenceStillGuardsOriginal(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")),
		fixtureCheck(t, "mutates", "change-tracked"))
	verifyEvidence(t, "--only=check")
	latest := verifyEvidence(t, "--only=check", "--force")
	mixed := verificationJSON(t, context.Background(), 1)
	reused := mixed.Results[0]
	if reused.SourceRunID != latest.RunID || !hasWarning(reused.Warnings, "REUSE_STATE_UNCERTAIN") {
		t.Fatalf("fixture did not record an inapplicable reuse attempt: %+v", reused)
	}
	repo.write("tracked", "state A\n")
	statusEvidence(t, "REUSABLE")
	if err := os.Rename(filepath.Join(repo.root, latest.EvidenceDirectory), filepath.Join(repo.root, "review", "moved")); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "INVALID")
	recovered := verifyEvidence(t, "--only=check")
	if recovered.Counts.Executed != 1 || !hasWarning(recovered.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") ||
		strings.Count(readFixtureFile(t, repo.root, "sequence"), "\n") != 3 {
		t.Fatalf("missing source was not diagnosed and replaced with an actual execution: %+v", recovered)
	}
	if next := verifyEvidence(t, "--only=check"); next.Results[0].SourceRunID != recovered.RunID {
		t.Fatalf("fresh actual execution did not supersede damaged history: %+v", next)
	}
}

func TestR2RestoredDirectoryDoesNotHideNewerFailure(t *testing.T) {
	for _, mode := range []string{"legacy-looking name", "renamed with pending checksum", "renamed with pending manifest"} {
		t.Run(mode, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
			verifyEvidence(t)
			repo.write(".outcome", "fail")
			failed := verificationJSON(t, context.Background(), 1, "--force")
			repo.remove(".outcome")
			name := "20000101T010000Z-" + strings.Repeat("a", 26)
			run := filepath.Join(repo.root, failed.EvidenceDirectory)
			var pending string
			switch mode {
			case "renamed with pending checksum":
				name, pending = "restored", "manifest.sha256"
			case "renamed with pending manifest":
				name, pending = "restored", "manifest.json"
			}
			if pending != "" {
				if err := os.Rename(filepath.Join(run, pending), filepath.Join(run, pending+".pending")); err != nil {
					t.Fatal(err)
				}
			}
			renameRun(t, repo, failed, name)
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(filepath.Join(filepath.Dir(run), name), old, old); err != nil {
				t.Fatal(err)
			}
			statusEvidence(t, "INVALID")
			fresh := verifyEvidence(t)
			if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") {
				t.Fatalf("a renamed failure did not block fallback: %+v", fresh)
			}
			if next := verifyEvidence(t); next.Results[0].SourceRunID != fresh.RunID {
				t.Fatalf("older damage blocked a fresh actual result: %+v", next)
			}
		})
	}
}

func TestR2ManifestWarningsAndExplicitLaunchPath(t *testing.T) {
	for _, mode := range []string{"explicit path conflict", "executable changed", "working tree changed"} {
		t.Run(mode, func(t *testing.T) {
			check := optIn(fixtureCheck(t, "check", "controlled-record"))
			repo := evidenceFixture(t, "", check)
			verifyEvidence(t)
			var target verification.Report
			if mode == "explicit path conflict" {
				repo.write(".outcome", "fail")
				target = verificationJSON(t, context.Background(), 1, "--force")
				repo.remove(".outcome")
			} else {
				target = verifyEvidence(t, "--force")
			}
			body := manifestBody(t, repo, target)
			var modified string
			switch mode {
			case "explicit path conflict":
				path, err := json.Marshal(check.Command)
				if err != nil {
					t.Fatal(err)
				}
				different, err := json.Marshal(filepath.Join(filepath.Dir(check.Command), "not-the-configured-executable"))
				if err != nil {
					t.Fatal(err)
				}
				modified = strings.Replace(body, `"path": `+string(path), `"path": `+string(different), 1)
			case "executable changed":
				modified = strings.Replace(body, `"evidence_complete": true,`,
					`"evidence_complete": true, "warnings": [{"code":"EXECUTABLE_CHANGED","message":"executable changed"}],`, 1)
			case "working tree changed":
				modified = strings.TrimSuffix(strings.TrimSpace(body), "}") +
					`,"warnings":[{"code":"WORKING_TREE_CHANGED","message":"working tree changed"}]}` + "\n"
			}
			if modified == body {
				t.Fatal("fixture did not modify the manifest")
			}
			rewriteManifest(repo, target.EvidenceDirectory, modified)
			statusEvidence(t, "INVALID")
			fresh := verifyEvidence(t)
			if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, "EVIDENCE_SEMANTIC_INVALID") {
				t.Fatalf("contradictory manifest did not block fallback: %+v", fresh)
			}
		})
	}
}

func TestR2MalformedSupersededManifestIsControlled(t *testing.T) {
	repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
	valid := verifyEvidence(t)
	report := verifyEvidence(t, "--force")
	body := manifestBody(t, repo, report)
	begin := manifestTimes(t, body)[0]
	stamp, err := time.Parse(time.RFC3339Nano, begin)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.ReplaceAll(body, "    \"working_tree_algorithm\": \"anslag-content-tree-v2\",\n", "")
	legacy = strings.Replace(legacy, "  \"reference_schema_version\": 1,\n", "", 1)
	legacy = strings.Replace(legacy, begin, stamp.Add(-time.Millisecond).Format(time.RFC3339Nano), 1)
	legacy = legacy[:strings.Index(legacy, `"results":`)] + `"results":[]}` + "\n"
	rewriteManifest(repo, report.EvidenceDirectory, legacy)

	t.Run("status", func(t *testing.T) {
		defer failOnPanic(t)
		statusEvidence(t, "INVALID")
	})
	t.Run("verify", func(t *testing.T) {
		defer failOnPanic(t)
		fresh := verifyEvidence(t)
		if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, "EVIDENCE_SEMANTIC_INVALID") {
			t.Fatalf("malformed history was not diagnosed or skipped to older PASS %s: %+v", valid.RunID, fresh)
		}
	})
}

func failOnPanic(t *testing.T) {
	t.Helper()
	if panicValue := recover(); panicValue != nil {
		t.Errorf("unexpected panic reading historical evidence: %v", panicValue)
	}
}
