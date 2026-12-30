package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/verification"
)

func TestCancelAfterDirectExit(t *testing.T) {
	for _, test := range []struct {
		name     string
		exitCode int
		next     bool
	}{{"zero with next", 0, true}, {"nonzero with next", 7, true}, {"zero only", 0, false}} {
		t.Run(test.name, func(t *testing.T) {
			exitCode := test.exitCode
			repo := gitFixture(t)
			repo.init()
			t.Setenv("GORACE", "atexit_sleep_ms=0")
			first := fixtureCheck(t, "draining", "exit-with-descendant", strconv.Itoa(exitCode))
			selected := 1
			if test.next {
				setChecks(t, repo, first, fixtureCheck(t, "next", "record", "not-started"))
				selected++
			} else {
				setChecks(t, repo, first)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			observed := make(chan error, 1)
			go func() {
				stop := time.Now().Add(4 * time.Second)
				for time.Now().Before(stop) {
					data, err := os.ReadFile(filepath.Join(repo.root, "processes"))
					var leader, descendant int
					if err == nil {
						if _, err := fmt.Sscan(string(data), &leader, &descendant); err == nil && processStopped(leader) {
							cancel()
							// The unfixed implementation lets the descendant finish
							// within the old drain interval when this gate opens.
							time.Sleep(180 * time.Millisecond)
							if err := os.WriteFile(filepath.Join(repo.root, "release"), nil, 0600); err != nil {
								observed <- err
								return
							}
							// A killed orphan can briefly be a zombie in CI.
							for end := time.Now().Add(time.Second); time.Now().Before(end); {
								if processStopped(descendant) {
									observed <- nil
									return
								}
								time.Sleep(5 * time.Millisecond)
							}
							observed <- fmt.Errorf("descendant %d was still running after cancellation", descendant)
							return
						}
					}
					time.Sleep(5 * time.Millisecond)
				}
				cancel()
				observed <- fmt.Errorf("did not observe direct process exit")
			}()
			report := verificationJSON(t, ctx, 1, "--trust-once")
			if err := <-observed; err != nil {
				t.Fatal(err)
			}
			if len(report.Results) != selected || report.Results[0].Outcome != verification.Cancelled ||
				report.Results[0].ExitCode == nil || *report.Results[0].ExitCode != exitCode ||
				report.Counts.Cancelled != 1 || report.Counts.Passed != 0 || report.Counts.Skipped != selected-1 ||
				(test.next && report.Results[1].Outcome != verification.Skipped) {
				t.Fatalf("unexpected cancellation during drain: %+v", report)
			}
			assertAbsent(t, repo.root, "descendant-finished")
			assertAbsent(t, repo.root, "sequence")
		})
	}
}

func TestNonzeroExitStopsUndrainedGroup(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	setChecks(t, repo, fixtureCheck(t, "draining", "exit-with-descendant", "7"),
		fixtureCheck(t, "next", "pass"))
	report := verificationJSON(t, context.Background(), 1, "--trust-once")
	if len(report.Results) != 2 || report.Results[0].Outcome != verification.Fail ||
		report.Results[0].ExitCode == nil || *report.Results[0].ExitCode != 7 || report.Results[1].Outcome != verification.Pass ||
		report.Results[0].EvidenceComplete || !strings.Contains(report.Results[0].Message, "drain limit") {
		t.Fatalf("unexpected drain result: %+v", report)
	}
	var leader, descendant int
	if _, err := fmt.Sscan(readFixtureFile(t, repo.root, "processes"), &leader, &descendant); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(time.Second); !processStopped(descendant); {
		if time.Now().After(end) {
			t.Fatalf("descendant %d survived the drain limit", descendant)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestAbnormalExitRetainsDiagnosticAndDrainWarning(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("POSIX shell is unavailable")
	}
	check := fixtureCheck(t, "signalled", "pass")
	check.Command = sh
	check.Args = []string{"-c", `sleep 4 & kill -TERM "$$"`}
	setChecks(t, repo, check)
	report := verificationJSON(t, context.Background(), 1, "--trust-once")
	result := report.Results[0]
	if result.Outcome != verification.Error || result.ExitCode != nil || result.EvidenceComplete ||
		!strings.Contains(result.Message, "signal: terminated") || strings.Count(result.Message, "drain limit") != 1 ||
		len(result.Warnings) != 1 || result.Warnings[0].Code != "OUTPUT_DRAIN_INCOMPLETE" {
		t.Fatalf("lost or duplicated abnormal termination or drain evidence: %+v", result)
	}
	data := readFixtureFile(t, repo.root, report.EvidenceDirectory+"/manifest.json")
	if !strings.Contains(data, `"process_status": "signal: terminated"`) ||
		!strings.Contains(data, `"evidence_complete": false`) || !strings.Contains(data, `"outcome": "ERROR"`) {
		t.Fatalf("unexpected manifest: %s", data)
	}
}

func TestTimeoutDuringOutputDrain(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	first := fixtureCheck(t, "draining", "exit-with-descendant", "0")
	first.Timeout = 1
	setChecks(t, repo, first, fixtureCheck(t, "next", "pass"))
	report := verificationJSON(t, context.Background(), 1, "--trust-once")
	if len(report.Results) != 2 || report.Results[0].Outcome != verification.Timeout ||
		report.Results[0].ExitCode == nil || *report.Results[0].ExitCode != 0 ||
		report.Counts.TimedOut != 1 || report.Counts.Cancelled != 0 || report.Results[1].Outcome != verification.Pass {
		t.Fatalf("unexpected timeout during drain: %+v", report)
	}
}

func processStopped(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return os.IsNotExist(err)
	}
	// Field 2 (comm) is parenthesised and can contain spaces.
	_, status, _ := strings.Cut(string(data), ") ")
	return strings.HasPrefix(status, "Z ") || strings.HasPrefix(status, "X ")
}
