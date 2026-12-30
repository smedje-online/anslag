package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"unicode/utf8"

	"github.com/smedje-online/anslag/internal/project"
	"github.com/smedje-online/anslag/internal/verification"
)

// Use the test executable itself so the fixture works without a shell or
// additional development tools, including when tests run on Windows.
func TestMain(m *testing.M) {
	if code, worker := verification.OutputWorker(os.Args[1:]); worker {
		os.Exit(code)
	}
	if len(os.Args) > 2 && os.Args[1] == "anslag-test-command" {
		os.Exit(testCommand(os.Args[2], os.Args[3:]))
	}
	if len(os.Args) > 2 && os.Args[1] == "anslag-test-cli" {
		os.Exit(Run(os.Args[2:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func testCommand(mode string, args []string) int {
	switch mode {
	case "pass":
		fmt.Fprintln(os.Stdout, "fixture stdout")
		fmt.Fprintln(os.Stderr, "fixture stderr")
	case "fail":
		fmt.Fprintln(os.Stderr, "failed fixture")
		return 7
	case "long-lines":
		fmt.Fprint(os.Stdout, strings.Repeat("x", 1<<20))
		fmt.Fprint(os.Stderr, strings.Repeat("æ", 2100)+"\n"+strings.Repeat("another line\n", 12))
		return 11
	case "many-lines":
		fmt.Fprint(os.Stderr, strings.Repeat("diagnostic line\n", 50))
		return 11
	case "record", "controlled-record", "cached-record":
		if mode == "cached-record" {
			if _, err := os.Stat(".tool-cache"); os.IsNotExist(err) {
				if os.WriteFile(".tool-cache", nil, 0600) != nil {
					return 89
				}
				args = []string{"tool cache miss"}
			} else {
				args = []string{"tool cache hit"}
			}
			fmt.Fprintln(os.Stdout, "cached fixture")
			time.Sleep(25 * time.Millisecond)
		}
		file, err := os.OpenFile("sequence", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return 90
		}
		if json.NewEncoder(file).Encode(args) != nil || file.Close() != nil {
			return 91
		}
		if mode == "controlled-record" {
			if _, err := os.Stat(".outcome"); err == nil {
				return 7
			}
		}
	case "change-tracked":
		file, err := os.OpenFile("tracked", os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return 88
		}
		if _, err := fmt.Fprintln(file, "changed"); err != nil || file.Close() != nil {
			return 89
		}
	case "remove-source-log":
		files, err := filepath.Glob("review/anslag/evidence/*/cacheable.stdout.log")
		if err != nil || len(files) != 1 || os.Remove(files[0]) != nil {
			return 88
		}
	case "record-tracked":
		content, err := os.ReadFile("tracked")
		if err != nil {
			return 88
		}
		file, err := os.OpenFile("sequence", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return 89
		}
		if _, err := file.Write(content); err != nil || file.Close() != nil {
			return 90
		}
		if string(content) != "state A\n" {
			return 7
		}
	case "move-evidence-source":
		id, err := os.ReadFile(".outcome")
		if err != nil || os.Rename(filepath.Join("review/anslag/evidence", string(id)), "review/relocated-source") != nil {
			return 88
		}
	case "overwrite-evidence-log":
		files, err := filepath.Glob("review/anslag/evidence/*/cacheable.stdout.log")
		if err != nil || len(files) != 1 {
			return 88
		}
		info, err := os.Stat(files[0])
		if err != nil || os.WriteFile(files[0], []byte(strings.Repeat("x", int(info.Size()))), 0600) != nil {
			return 89
		}
	case "wait", "controlled-wait":
		marker := "started"
		if mode == "controlled-wait" {
			if _, err := os.Stat(".outcome"); os.IsNotExist(err) {
				return 0
			}
			marker = ".input"
		}
		if err := os.WriteFile(marker, []byte(strconv.Itoa(os.Getpid())), 0600); err != nil {
			return 92
		}
		time.Sleep(15 * time.Second)
	case "obstruct-reference-publication":
		if _, err := os.Stat(".outcome"); os.IsNotExist(err) {
			return 0
		}
		if os.Rename(currentFixturePath, currentFixturePath+".saved") != nil || os.Mkdir(currentFixturePath, 0700) != nil {
			return 88
		}
	case "hold-pipes":
		child := exec.Command(os.Args[0], "anslag-test-command", "idle")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if child.Start() != nil {
			return 93
		}
		_ = child.Process.Release()
	case "idle":
		time.Sleep(3 * time.Second)
	case "exit-with-descendant":
		child := exec.Command(os.Args[0], "anslag-test-command", "wait-for-release")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if child.Start() != nil {
			return 94
		}
		control := fmt.Sprintf("%d %d\n", os.Getpid(), child.Process.Pid)
		_ = child.Process.Release()
		if os.WriteFile("processes.pending", []byte(control), 0600) != nil ||
			os.Rename("processes.pending", "processes") != nil {
			return 95
		}
		code, _ := strconv.Atoi(args[0])
		return code
	case "wait-for-release":
		until := time.Now().Add(4 * time.Second)
		for time.Now().Before(until) {
			if _, err := os.Stat("release"); err == nil {
				if os.WriteFile("descendant-finished", nil, 0600) != nil {
					return 96
				}
				return 0
			}
			time.Sleep(5 * time.Millisecond)
		}
		return 97
	case "burst-and-wait":
		fmt.Fprint(os.Stdout, strings.Repeat("x", 1<<20))
		fmt.Fprintln(os.Stderr, "captured stderr")
		if os.WriteFile("burst-complete", nil, 0600) != nil {
			return 98
		}
		time.Sleep(8 * time.Second)
	default:
		return 99
	}
	return 0
}

func fixtureCheck(t *testing.T, id, mode string, args ...string) project.Check {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return project.Check{ID: id, Command: executable, Timeout: 30, Args: append([]string{"anslag-test-command", mode}, args...)}
}

func setChecks(t *testing.T, repo fixture, checks ...project.Check) string {
	t.Helper()
	type entry struct {
		ID      string   `json:"id"`
		Command string   `json:"command"`
		Args    []string `json:"args"`
		Timeout int64    `json:"timeout"`
		Reuse   bool     `json:"reuse,omitempty"`
	}
	cfg := struct {
		Version      int     `json:"version"`
		Verification []entry `json:"verification"`
	}{Version: 1}
	for _, check := range checks {
		cfg.Verification = append(cfg.Verification, entry{check.ID, check.Command, check.Args, check.Timeout, check.Reuse})
	}
	data, err := json.Marshal(cfg) // JSON is a YAML subset.
	if err != nil {
		t.Fatal(err)
	}
	repo.write("anslag.yaml", string(data)+"\n")
	return string(data) + "\n"
}

func verificationJSON(t *testing.T, ctx context.Context, wantCode int, flags ...string) verification.Report {
	t.Helper()
	args := append([]string{"verify", "--json"}, flags...)
	var stdout, stderr bytes.Buffer
	code := run(ctx, args, nil, &stdout, &stderr, false)
	var response response
	if err := json.Unmarshal(stdout.Bytes(), &response); err != nil {
		t.Fatalf("invalid JSON: %v\n%s\n%s", err, stdout.String(), stderr.String())
	}
	if code != wantCode || stderr.Len() != 0 || response.SchemaVersion != 1 || response.Command != "verify" ||
		response.OK != (code == 0) || code != 0 && (response.Error == nil || response.Error.ExitCode != code) {
		t.Fatalf("exit=%d, stdout=%s, stderr=%s", code, &stdout, &stderr)
	}
	var report verification.Report
	if len(response.Data) != 0 {
		if err := json.Unmarshal(response.Data, &report); err != nil {
			t.Fatal(err)
		}
	}
	return report
}

func readFixtureFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func readLog(t *testing.T, repo fixture, report verification.Report, name string) string {
	t.Helper()
	if name == "" || filepath.Base(name) != name || filepath.IsAbs(name) ||
		report.EvidenceDirectory != "review/anslag/evidence/"+report.RunID {
		t.Fatalf("invalid relative log reference: directory=%q, file=%q", report.EvidenceDirectory, name)
	}
	return readFixtureFile(t, repo.root, filepath.Join(report.EvidenceDirectory, name))
}

func assertAbsent(t *testing.T, root, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
		t.Fatalf("%s should not exist: %v", name, err)
	}
}

func TestVerificationSelectionOrderAndLogs(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	if err := os.Mkdir(filepath.Join(repo.root, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	args := []string{"with space", "&&", "$HOME", `quote"`, "", "-flag"}
	setChecks(t, repo, fixtureCheck(t, "first", "record", args...),
		fixtureCheck(t, "echo", "pass"), fixtureCheck(t, "last", "record", "last"))
	t.Chdir(filepath.Join(repo.root, "sub"))
	report := verificationJSON(t, ctx, 0, "--trust-once")
	if report.Root != "" || report.Counts.Selected != 3 || report.Counts.Passed != 3 ||
		len(report.Results) != 3 || report.Results[1].Execution != "executed" || report.Results[1].Details != nil || report.Results[1].ExitCode == nil ||
		*report.Results[1].ExitCode != 0 {
		t.Fatalf("unexpected compact report: %+v", report)
	}
	raw := readFixtureFile(t, repo.root, "sequence")
	var got []string
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != 2 || json.Unmarshal([]byte(lines[0]), &got) != nil || !reflect.DeepEqual(got, args) || lines[1] != `["last"]` {
		t.Fatalf("wrong arguments, order or working directory: %s", raw)
	}
	log := report.Results[1]
	if readLog(t, repo, report, log.StdoutLog) != "fixture stdout\n" ||
		readLog(t, repo, report, log.StderrLog) != "fixture stderr\n" {
		t.Fatal("command streams were not logged separately")
	}
	selected := verificationJSON(t, ctx, 0, "--trust-once", "--only", "echo", "--verbose")
	if selected.RunID == report.RunID || len(selected.Results) != 1 || selected.Results[0].ID != "echo" ||
		selected.Results[0].Details == nil || selected.Root == "" || selected.Counts.Skipped != 0 ||
		readLog(t, repo, report, log.StdoutLog) != "fixture stdout\n" ||
		readLog(t, repo, selected, selected.Results[0].StdoutLog) != "fixture stdout\n" ||
		readLog(t, repo, selected, selected.Results[0].StderrLog) != "fixture stderr\n" {
		t.Fatalf("unexpected verbose selection: %+v", selected)
	}
	var stdout bytes.Buffer
	stderr, err := os.Create(filepath.Join(t.TempDir(), "live.txt"))
	if err != nil {
		t.Fatal(err)
	}
	code := run(ctx, []string{"verify", "--only=echo", "--trust-once", "--verbose"}, nil, &stdout, stderr, false)
	if err := stderr.Close(); err != nil {
		t.Fatal(err)
	}
	live := readFixtureFile(t, filepath.Dir(stderr.Name()), filepath.Base(stderr.Name()))
	if code != 0 || !strings.Contains(stdout.String(), "Passed        1/1") ||
		!strings.Contains(live, "fixture stdout") || !strings.Contains(live, "fixture stderr") ||
		!strings.Contains(live, "timeout 30s") {
		t.Fatalf("verbose text: exit=%d, stdout=%q, stderr=%q", code, &stdout, live)
	}
	verificationJSON(t, ctx, 2, "--trust-once", "--only", "unknown")
}

func TestVerificationFailuresContinueAndDiagnosticsAreBounded(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	slow := fixtureCheck(t, "slow", "wait")
	slow.Timeout = 1
	setChecks(t, repo, fixtureCheck(t, "failure", "fail"),
		project.Check{ID: "missing", Command: filepath.Join(repo.root, "not-installed"), Args: []string{}, Timeout: 1},
		slow, fixtureCheck(t, "large", "long-lines"), fixtureCheck(t, "lines", "many-lines"),
		fixtureCheck(t, "last", "record", "after"))
	got := verificationJSON(t, context.Background(), 1, "--trust-once")
	wantCounts := verification.Counts{Selected: 6, Passed: 1, Failed: 3, Errors: 1, TimedOut: 1, Executed: 6}
	if got.Counts != wantCounts || len(got.Results) != 6 || got.Results[0].ExitCode == nil || *got.Results[0].ExitCode != 7 ||
		got.Results[1].Outcome != verification.Error || got.Results[2].Outcome != verification.Timeout ||
		got.Results[5].Outcome != verification.Pass || readFixtureFile(t, repo.root, "sequence") != "[\"after\"]\n" {
		t.Fatalf("unexpected mixed results: %+v", got)
	}
	large, lines := got.Results[3], got.Results[4]
	if utf8.RuneCountInString(large.Diagnostic) != 2000 || strings.Count(lines.Diagnostic, "\n") != 9 ||
		len(readLog(t, repo, got, large.StdoutLog)) != 1<<20 {
		t.Fatalf("incorrect diagnostic or log limits: %d characters, %d lines",
			utf8.RuneCountInString(large.Diagnostic), strings.Count(lines.Diagnostic, "\n")+1)
	}
	code, stdout, stderr := invoke("verify", "--only", "failure", "--trust-once")
	if code != 1 || !strings.Contains(stdout, "Failures") || !strings.Contains(stdout, "failed fixture") ||
		!strings.Contains(stdout, ".stderr.log") || !strings.HasPrefix(stderr, "Error:") {
		t.Fatalf("compact failure: exit=%d, stdout=%s, stderr=%s", code, stdout, stderr)
	}
}

func TestVerificationCancellation(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	setChecks(t, repo, fixtureCheck(t, "running", "wait"), fixtureCheck(t, "not-started", "record", "bad"))
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := os.Stat(filepath.Join(repo.root, "started")); err == nil {
					cancel()
					return
				}
			}
		}
	}()
	start := time.Now()
	report := verificationJSON(t, ctx, 1, "--trust-once")
	<-stopped
	if report.Counts.Cancelled != 1 || report.Counts.Skipped != 1 || len(report.Results) != 2 ||
		report.Results[0].Outcome != verification.Cancelled || report.Results[1].StdoutLog != "" || time.Since(start) >= 8*time.Second {
		t.Fatalf("unexpected cancellation: %+v", report)
	}
	assertAbsent(t, repo.root, "sequence")
}

func TestVerificationDoesNotWaitForInheritedPipes(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	setChecks(t, repo, fixtureCheck(t, "held", "hold-pipes"), fixtureCheck(t, "next", "pass"))
	report := verificationJSON(t, context.Background(), 1, "--trust-once")
	if len(report.Results) != 2 || report.Results[0].Outcome != verification.Error ||
		report.Results[0].ExitCode == nil || *report.Results[0].ExitCode != 0 ||
		report.Results[1].Outcome != verification.Pass {
		t.Fatalf("unexpected result for inherited pipe: %+v", report)
	}
}

func TestVerificationStorageFailure(t *testing.T) {
	t.Run("blocked directory", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init()
		setChecks(t, repo, fixtureCheck(t, "first", "record", "bad"))
		repo.write("review", "not a directory")
		verificationJSON(t, context.Background(), 3, "--trust-once")
		assertAbsent(t, repo.root, "sequence")
	})
	t.Run("linked directory", func(t *testing.T) {
		repo := gitFixture(t)
		repo.init()
		setChecks(t, repo, fixtureCheck(t, "first", "record", "bad"))
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(repo.root, "review")); err != nil {
			if runtime.GOOS == "windows" {
				t.Skipf("symlink not available: %v", err)
			}
			t.Fatal(err)
		}
		verificationJSON(t, context.Background(), 3, "--trust-once")
		if _, err := os.Stat(filepath.Join(outside, "anslag")); !os.IsNotExist(err) {
			t.Fatalf("linked directory was used: %v", err)
		}
		assertAbsent(t, repo.root, "sequence")
	})
}

func TestInvalidConfigurationPrecedesExecution(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	config := setChecks(t, repo, fixtureCheck(t, "selected", "record", "bad"))
	config = strings.TrimSuffix(strings.TrimSpace(config), `]}`) + `,{"id":"invalid","command":23}]}`
	repo.write("anslag.yaml", config)
	verificationJSON(t, context.Background(), 2, "--trust-once", "--only", "selected")
	assertAbsent(t, repo.root, "sequence")
	assertAbsent(t, repo.root, "review")
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), []string{"status", "--json"}, nil, &stdout, &stderr, false)
	if code != 2 || !strings.Contains(stdout.String(), `"configuration_state":"invalid"`) ||
		!strings.Contains(stdout.String(), `"trust_state":"not_applicable"`) || stderr.Len() != 0 {
		t.Fatalf("invalid configuration status: %d %s %s", code, &stdout, &stderr)
	}
}

func TestVerificationArguments(t *testing.T) {
	for _, args := range [][]string{
		{"verify", "--only", "--json"}, {"verify", "--only", "one", "--only", "two", "--json"},
		{"status", "--force", "--json"}, {"verify", "--list", "--json"},
		{"trust", "--revoke", "--list", "--json"}, {"trust", "--json"},
	} {
		command := args[0]
		invokeJSON(t, 2, command, args...)
	}
	for _, command := range []string{"trust", "verify"} {
		invokeJSON(t, 0, command, command, "--help", "--json")
	}
	invokeJSON(t, 0, "verify", "verify", "--force", "--help", "--json")
}

func readTrustFixture(t *testing.T) ([]byte, string) {
	t.Helper()
	home, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, "anslag", "trust.json")
	content, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return content, path
}

func setTrustFixture(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), fs.FileMode(0700)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
}
