package verification

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode"

	"github.com/smedje-online/anslag/internal/project"
)

type Outcome string

const (
	Pass      Outcome = "PASS"
	Fail      Outcome = "FAIL"
	Error     Outcome = "ERROR"
	Timeout   Outcome = "TIMEOUT"
	Cancelled Outcome = "CANCELLED"
	Skipped   Outcome = "SKIPPED"
)

type Counts struct {
	Selected  int `json:"selected"`
	Passed    int `json:"passed"`
	Failed    int `json:"failed"`
	Errors    int `json:"errors"`
	TimedOut  int `json:"timed_out"`
	Cancelled int `json:"cancelled"`
	Skipped   int `json:"skipped"`
}

type Result struct {
	ID         string         `json:"id"`
	Outcome    Outcome        `json:"outcome"`
	DurationMS int64          `json:"duration_ms"`
	ExitCode   *int           `json:"exit_code,omitempty"`
	Message    string         `json:"message,omitempty"`
	Diagnostic string         `json:"diagnostic,omitempty"`
	StdoutLog  string         `json:"stdout_log,omitempty"`
	StderrLog  string         `json:"stderr_log,omitempty"`
	Execution  *project.Check `json:"execution,omitempty"`
}

type Report struct {
	RunID             string   `json:"run_id"`
	EvidenceDirectory string   `json:"evidence_directory,omitempty"`
	DurationMS        int64    `json:"duration_ms"`
	Counts            Counts   `json:"counts"`
	Results           []Result `json:"results"`
	Root              string   `json:"working_directory,omitempty"`
	LiveError         string   `json:"-"`
}

// Run executes an already authorised selection. An error is reserved for
// runner failures, such as lost logging. Command failures are result data.
func Run(ctx context.Context, root string, checks []project.Check, verbose bool, live io.Writer) (Report, error) {
	started := time.Now()
	report := Report{Counts: Counts{Selected: len(checks)}, Results: make([]Result, 0, len(checks))}
	if verbose {
		report.Root = root
	}
	dir, runID, err := newRun(root)
	if err != nil {
		return report, fmt.Errorf("create verification logs: %w", err)
	}
	defer dir.Close()
	report.RunID = runID
	report.EvidenceDirectory = filepath.ToSlash(filepath.Join("review", "anslag", "evidence", runID))
	display := startPresentation(live)
	for _, check := range checks {
		result := Result{ID: check.ID}
		if ctx.Err() != nil {
			result.Outcome = Skipped
			result.Message = "Execution was cancelled before this check started."
		} else {
			result, err = runCheck(ctx, root, dir, check, display)
		}
		if verbose {
			result.Execution = &check
		}
		report.Results = append(report.Results, result)
		report.Counts.add(result.Outcome)
		if err != nil && ctx.Err() == nil {
			break
		}
	}
	if liveErr := display.finish(); liveErr != nil {
		report.LiveError = "Could not present all live verification output: " + liveErr.Error()
	}
	if ctx.Err() != nil && len(report.Results) != 0 {
		last := &report.Results[len(report.Results)-1]
		if last.Outcome == Pass {
			last.Outcome, last.Message = Cancelled, "Execution was cancelled before verification completed."
			report.Counts.Passed--
			report.Counts.Cancelled++
		}
	}
	report.DurationMS = time.Since(started).Milliseconds()
	return report, err
}

func (c *Counts) add(outcome Outcome) {
	switch outcome {
	case Pass:
		c.Passed++
	case Fail:
		c.Failed++
	case Error:
		c.Errors++
	case Timeout:
		c.TimedOut++
	case Cancelled:
		c.Cancelled++
	case Skipped:
		c.Skipped++
	}
}

func runCheck(parent context.Context, root string, dir *os.Root, check project.Check, live *presentation) (Result, error) {
	started := time.Now()
	result := Result{ID: check.ID, Outcome: Error}
	stdout, stderr, err := openLogs(dir, check.ID, &result)
	if err != nil {
		result.Message = "Could not open command logs."
		return result, fmt.Errorf("create logs for %q: %w", check.ID, err)
	}
	out := logStream{file: stdout, live: live}
	diagnostics := logStream{file: stderr, live: live}
	if live != nil {
		live.offer(fmt.Appendf(nil, "\n[%s] %q %q (timeout %ds; directory %q)\n", check.ID, check.Command, check.Args, check.Timeout, root))
	}
	var cmd *exec.Cmd
	var command, capture error
	var truncated bool
	ctx := parent
	executable, err := resolveExecutable(root, check.Command)
	switch {
	case parent.Err() != nil:
		result.Outcome = Skipped
		result.Message = "Execution was cancelled before this check started."
	case err != nil:
		result.Message = "Could not resolve the executable: " + err.Error()
	default:
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, time.Duration(check.Timeout)*time.Second)
		defer cancel()
		cmd = exec.Command(executable, check.Args...)
		cmd.Dir = root
		configureProcess(cmd)
		command, capture, truncated = waitForCheck(ctx, cmd, &out, &diagnostics)
		if cmd.ProcessState != nil && cmd.ProcessState.ExitCode() >= 0 {
			code := cmd.ProcessState.ExitCode()
			result.ExitCode = &code
		}
	}

	interrupted := ctx.Err() != nil
	syncErr := errors.Join(stdout.Sync(), stderr.Sync())
	if cmd != nil {
		if ctx.Err() != nil && !interrupted && cmd.Process != nil {
			capture = errors.Join(capture, terminateProcess(cmd))
		}
		result.Outcome, result.Message = classify(parent, ctx, command)
		if truncated && result.Outcome != Error {
			result.Message += " Inherited output pipes did not close before the drain limit; logs may be incomplete."
		}
		if result.Outcome == Cancelled && cmd.Process == nil {
			result.Outcome, result.Message = Skipped, "Execution was cancelled before this check started."
		}
	}
	var logErr error
	if result.Outcome != Pass && result.Outcome != Skipped {
		result.Diagnostic, logErr = excerpt(stderr)
		if logErr == nil && result.Diagnostic == "" {
			result.Diagnostic, logErr = excerpt(stdout)
		}
	}
	result.DurationMS = time.Since(started).Milliseconds()
	if err := errors.Join(capture, out.err, diagnostics.err, logErr, syncErr, stdout.Close(), stderr.Close()); err != nil {
		result.Outcome, result.Message = Error, "Could not retain the complete command logs."
		return result, fmt.Errorf("store logs for %q: %w", check.ID, err)
	}
	return result, nil
}

func classify(parent, command context.Context, err error) (Outcome, string) {
	var exit *exec.ExitError
	switch {
	case parent.Err() != nil:
		return Cancelled, "Execution was cancelled."
	case errors.Is(command.Err(), context.DeadlineExceeded):
		return Timeout, "The configured timeout was exceeded."
	case err == nil:
		return Pass, ""
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return Fail, fmt.Sprintf("Exit code %d.", exit.ExitCode())
	default:
		return Error, "Command did not complete normally: " + err.Error()
	}
}

func resolveExecutable(root, name string) (string, error) {
	if filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		if !filepath.IsAbs(name) {
			if filepath.VolumeName(name) != "" || os.IsPathSeparator(name[0]) {
				return "", errors.New("use a fully absolute path or a path relative to the repository")
			}
			name = filepath.Join(root, name)
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("use an explicit path for an executable resolved from a relative PATH entry")
	}
	if runtime.GOOS == "windows" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".bat", ".cmd":
			return "", errors.New("batch files require an explicitly configured command interpreter")
		}
	}
	return path, nil
}

type logStream struct {
	file *os.File
	live *presentation
	err  error
}

func (s *logStream) Write(data []byte) (int, error) {
	n, err := s.file.Write(data)
	s.err = err
	s.live.offer(data[:n])
	return n, err
}

func excerpt(file *os.File) (string, error) {
	const maxChars, maxLines = 2000, 10
	data, err := io.ReadAll(io.NewSectionReader(file, 0, 4*maxChars))
	if err != nil {
		return "", err
	}
	var text strings.Builder
	chars, lines := 0, 1
	for _, r := range strings.TrimSpace(string(data)) {
		if chars >= maxChars || (r == '\n' && lines >= maxLines) {
			break
		}
		if r == '\n' {
			lines++
		} else if r != '\t' && !unicode.IsPrint(r) {
			continue
		}
		text.WriteRune(r)
		chars++
	}
	return strings.TrimSpace(text.String()), nil
}
