package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/verification"
)

func TestBlockedOrFailedLiveOutput(t *testing.T) {
	for _, mode := range []string{"timeout", "cancellation", "failed destination"} {
		t.Run(mode, func(t *testing.T) {
			repo := gitFixture(t)
			repo.init()
			t.Setenv("GORACE", "atexit_sleep_ms=0")
			first := fixtureCheck(t, "first", "burst-and-wait")
			first.Timeout = 1
			if mode == "failed destination" {
				first = fixtureCheck(t, "first", "long-lines")
			} else if mode == "cancellation" {
				first.Timeout = 8
			}
			setChecks(t, repo, first, fixtureCheck(t, "next", "record", "after"))
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer writer.Close()
			// Bound the original regression, but keep the receiver stalled well
			// beyond the check deadline. Fixed code must not need this close.
			forcedClose := time.AfterFunc(4*time.Second, func() { _ = reader.Close() })
			defer forcedClose.Stop()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan struct{})
			if mode == "cancellation" {
				go func() {
					defer close(cancelled)
					for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
						if _, err := os.Stat(filepath.Join(repo.root, "burst-complete")); err == nil {
							break
						}
						time.Sleep(5 * time.Millisecond)
					}
					cancel()
				}()
			} else if mode == "failed destination" {
				reader.Close()
			}
			start := time.Now()
			data, failure := verify(ctx, invocation{verbose: true, trustOnce: true}, nil, writer, false)
			if mode == "cancellation" {
				<-cancelled
			}
			report, ok := data.(verification.Report)
			if !ok || failure == nil || len(report.Results) != 2 || time.Since(start) >= 3*time.Second {
				t.Fatalf("live output disrupted the runner: report=%+v error=%+v elapsed=%s", data, failure, time.Since(start))
			}
			if !strings.Contains(failure.Message, "live") && mode != "cancellation" {
				t.Fatalf("live presentation failure was not reported: %+v", failure)
			}
			if mode == "cancellation" {
				if report.Results[0].Outcome != verification.Cancelled || report.Results[1].Outcome != verification.Skipped ||
					failure.ExitCode != 1 || report.LiveError == "" {
					t.Fatalf("wrong cancellation outcomes: %+v", report)
				}
				assertAbsent(t, repo.root, "sequence")
			} else {
				want := verification.Timeout
				if mode == "failed destination" {
					want = verification.Fail
				}
				if report.Results[0].Outcome != want || report.Results[1].Outcome != verification.Pass || failure.ExitCode != 3 ||
					readFixtureFile(t, repo.root, "sequence") != "[\"after\"]\n" {
					t.Fatalf("wrong verification outcomes: %+v", report)
				}
			}
			if size := len(readLog(t, repo, report, report.Results[0].StdoutLog)); size != 1<<20 {
				t.Fatalf("authoritative stdout size = %d", size)
			}
			if !report.Results[0].EvidenceComplete {
				t.Fatalf("live presentation failure marked complete authoritative logs incomplete: %+v", report.Results[0])
			}
			stderr := readLog(t, repo, report, report.Results[0].StderrLog)
			if !strings.Contains(stderr, "captured stderr") && mode != "failed destination" ||
				mode == "failed destination" && len(stderr) <= 2000 {
				t.Fatalf("lost authoritative stderr: %q", stderr)
			}
		})
	}
}

func TestVerboseReportWithCombinedBlockedOutput(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	setChecks(t, repo, fixtureCheck(t, "first", "long-lines"), fixtureCheck(t, "next", "record", "after"))
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	forcedClose := time.AfterFunc(4*time.Second, func() { _ = reader.Close() })
	defer forcedClose.Stop()
	start := time.Now()
	if code := run(context.Background(), []string{"verify", "--verbose", "--trust-once"}, nil, writer, writer, false); code != 3 ||
		time.Since(start) >= 3*time.Second {
		t.Fatalf("combined blocked output: exit=%d elapsed=%s", code, time.Since(start))
	}
	if readFixtureFile(t, repo.root, "sequence") != "[\"after\"]\n" {
		t.Fatal("presentation failure prevented the next check")
	}
}
