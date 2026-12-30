package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestR3TruncatedBackdatedHistoryBlocksFallback(t *testing.T) {
	for _, mode := range []string{"legacy-looking name", "renamed with pending checksum"} {
		t.Run(mode, func(t *testing.T) {
			repo := evidenceFixture(t, "", optIn(fixtureCheck(t, "check", "controlled-record")))
			earlier := verifyEvidence(t)
			repo.write(".outcome", "fail")
			later := verificationJSON(t, context.Background(), 1, "--force")
			repo.remove(".outcome")
			body := strings.TrimSpace(manifestBody(t, repo, later))
			truncated := strings.TrimSuffix(body, "}")
			if truncated == body {
				t.Fatal("fixture did not truncate the manifest")
			}
			repo.write(later.EvidenceDirectory+"/manifest.json", truncated)

			name := "20000101T010000Z-" + strings.Repeat("a", 26)
			run := filepath.Join(repo.root, later.EvidenceDirectory)
			if mode == "renamed with pending checksum" {
				name = "restored"
				if err := os.Rename(filepath.Join(run, "manifest.sha256"), filepath.Join(run, "manifest.sha256.pending")); err != nil {
					t.Fatal(err)
				}
			}
			renameRun(t, repo, later, name)
			active := filepath.Dir(run)
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(filepath.Join(active, name), old, old); err != nil {
				t.Fatal(err)
			}
			t.Run("status", func(t *testing.T) { statusEvidence(t, "INVALID") })
			fresh := verifyEvidence(t)
			if fresh.Counts.Executed != 1 || !hasWarning(fresh.Results[0].Warnings, "EVIDENCE_SOURCE_MISSING") ||
				strings.Count(readFixtureFile(t, repo.root, "sequence"), "\n") != 3 {
				t.Fatalf("unorderable history allowed fallback to earlier PASS %s: %+v", earlier.RunID, fresh)
			}
			if readFixtureFile(t, active, filepath.Join(name, "manifest.json")) != truncated ||
				readFixtureFile(t, active, filepath.Join(earlier.RunID, "manifest.json")) == "" {
				t.Fatal("the damaged and older evidence was not preserved")
			}
			if next := verifyEvidence(t); next.Results[0].SourceRunID != fresh.RunID {
				t.Fatalf("recovery did not reuse only the fresh actual result: %+v", next)
			}
		})
	}
}
