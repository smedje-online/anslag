package verification

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/smedje-online/anslag/internal/fingerprint"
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
	Executed  int `json:"executed"`
	Reused    int `json:"reused"`
}

type Result struct {
	ID               string         `json:"id"`
	Outcome          Outcome        `json:"outcome"`
	DurationMS       int64          `json:"duration_ms"`
	ExitCode         *int           `json:"exit_code,omitempty"`
	Message          string         `json:"message,omitempty"`
	Diagnostic       string         `json:"diagnostic,omitempty"`
	StdoutLog        string         `json:"stdout_log,omitempty"`
	StderrLog        string         `json:"stderr_log,omitempty"`
	Execution        string         `json:"execution"`
	SourceRunID      string         `json:"source_run_id,omitempty"`
	EvidenceComplete bool           `json:"evidence_complete"`
	Warnings         []Warning      `json:"warnings,omitempty"`
	Details          *project.Check `json:"check,omitempty"`
	Decision         *decision      `json:"reuse_decision,omitempty"`
}

type Report struct {
	RunID             string    `json:"run_id"`
	EvidenceDirectory string    `json:"evidence_directory,omitempty"`
	DurationMS        int64     `json:"duration_ms"`
	ReusedRuntimeMS   int64     `json:"reused_runtime_ms"`
	Counts            Counts    `json:"counts"`
	Results           []Result  `json:"results"`
	Root              string    `json:"working_directory,omitempty"`
	LiveError         string    `json:"-"`
	Warnings          []Warning `json:"warnings,omitempty"`
	Interrupted       bool      `json:"-"`
}

type Options struct {
	Version      string
	Force        bool
	Verbose      bool
	TrustCurrent func() bool // nil for explicit one-run authority
}

var ErrConfigChanged = errors.New("anslag.yaml changed or became unreadable. Review the current configuration and try again.")
var ErrTrustChanged = errors.New("Execution authorisation changed. Review the current configuration and try again.")

// Run verifies an authorised selection. Command failures are result data;
// preparation, authorisation and runner failures are returned as errors.
func Run(ctx context.Context, root string, cfg project.Config, checks []project.Check, options Options, live io.Writer) (Report, error) {
	started := time.Now()
	report := Report{Counts: Counts{Selected: len(checks)}, Results: make([]Result, 0, len(checks))}
	if options.Verbose {
		report.Root = root
	}
	storage, err := openAnslagDirectory(root, true)
	if err != nil {
		return report, fmt.Errorf("open verification storage: %w", err)
	}
	defer storage.Close()
	evidence, err := openStorageDirectory(storage, "evidence", true)
	if err != nil {
		return report, fmt.Errorf("create verification logs: %w", err)
	}
	defer evidence.Close()
	lock, err := openRunLock(evidence, true)
	if err != nil {
		return report, fmt.Errorf("lock evidence storage: %w", err)
	}
	defer lock.Close()
	state, warnings := snapshot(root, cfg, nil, len(cfg.Inputs.Environment) != 0)
	if state.Configuration != cfg.Checksum {
		return report, ErrConfigChanged
	}
	references, referenceErr := readCurrent(storage)
	lookup := referenceLookup{evidence: evidence, current: references}
	if referenceErr != nil {
		lookup.failure = invalidCurrent(referenceErr)
	}
	planned := make([]executableIdentity, len(checks))
	choices := make([]decision, len(checks))
	beforeProbe := probeExecutables(root)
	for i, check := range checks {
		if ctx.Err() != nil {
			break
		}
		choices[i], planned[i] = decide(&lookup, options.Version, cfg, state, warnings, check, true, options.Force, beforeProbe)
	}
	current, err := project.Load(root)
	if err != nil || current.Checksum != cfg.Checksum {
		return report, ErrConfigChanged
	}
	trusted := options.TrustCurrent
	if trusted != nil && !trusted() {
		return report, ErrTrustChanged
	}
	reserved := time.Now().UTC()
	dir, runID, err := newRun(evidence, reserved)
	if err != nil {
		return report, fmt.Errorf("create verification logs: %w", err)
	}
	defer dir.Close()
	report.RunID = runID
	report.EvidenceDirectory = filepath.ToSlash(filepath.Join("review", "anslag", "evidence", runID))
	report.Warnings = warnings
	manifest := manifest{SchemaVersion: evidenceSchema, ReferenceSchema: currentSchema, RunID: runID, AnslagVersion: options.Version,
		StartedAt: reserved, State: state}
	var runnerErr error
	var display *presentation
	for i, check := range checks {
		record := executionRecord{Check: check, Result: Result{ID: check.ID, Outcome: Skipped, Execution: "skipped"}}
		switch {
		case ctx.Err() != nil:
			record.Message = "Execution was cancelled before this check started."
		case runnerErr != nil:
			record.Message = "A previous runner failure prevented this check from starting."
		default:
			choice := choices[i]
			if ctx.Err() != nil {
				record.Message = "Execution was cancelled before this check started."
			} else if choice.Class == "REUSABLE" {
				record = reusedRecord(check, choice)
			} else {
				if references.Checks[check.ID] != "" || referenceErr != nil {
					delete(references.Checks, check.ID)
					if err := writeCurrent(storage, references); err != nil {
						runnerErr = fmt.Errorf("invalidate current execution reference for %q: %w", check.ID, err)
						record.Message = "Could not invalidate the current execution reference before starting this check."
					} else {
						referenceErr = nil
					}
				}
				if runnerErr == nil {
					if display == nil && live != nil {
						display = startPresentation(live)
					}
					record, runnerErr = runCheck(ctx, root, dir, check, display)
				}
			}
			if choice.Warning != nil {
				record.Warnings = append(record.Warnings, *choice.Warning)
			}
			if options.Verbose {
				choice.ID = check.ID
				record.Decision = &choice
			}
		}
		if options.Verbose {
			record.Details = &check
		}
		manifest.Selected = append(manifest.Selected, check.ID)
		manifest.Results = append(manifest.Results, record)
	}
	if liveErr := display.finish(); liveErr != nil {
		report.LiveError = "Could not present all live verification output: " + liveErr.Error()
		report.Warnings = appendWarning(report.Warnings, Warning{"LIVE_OUTPUT_INCOMPLETE", report.LiveError})
	}
	report.Interrupted = ctx.Err() != nil
	if report.Interrupted && len(manifest.Results) != 0 {
		last := &manifest.Results[len(manifest.Results)-1]
		if last.Execution == "executed" && last.Outcome == Pass {
			last.Outcome, last.Message = Cancelled, "Execution was cancelled before verification completed."
		}
	}
	final, finalWarnings := snapshot(root, cfg, nil, false)
	for _, warning := range finalWarnings {
		report.Warnings = appendWarning(report.Warnings, warning)
	}
	recordChanges(&report, state, final)
	manifest.FinalState = final
	manifest.Consistent = state.known(cfg) && final.known(cfg) && state.same(final)
	report.Interrupted = ctx.Err() != nil
	authorised := trusted == nil || trusted()
	if !authorised {
		report.Warnings = appendWarning(report.Warnings, Warning{"AUTHORISATION_CHANGED", "Execution authorisation changed during verification."})
	}
	hasExecutions := slices.ContainsFunc(manifest.Results, func(r executionRecord) bool { return r.Execution == "executed" })
	afterProbe := probeExecutables(root)
	for i := range manifest.Results {
		record := &manifest.Results[i]
		if record.Execution == "executed" && record.EvidenceComplete {
			if err := validateLogs(dir, *record.Logs); err != nil {
				record.EvidenceComplete = false
				message := "Could not validate a retained command log: " + err.Error()
				record.Warnings = appendWarning(record.Warnings, Warning{"LOG_INTEGRITY_INVALID", message})
				runnerErr = errors.Join(runnerErr, fmt.Errorf("retain logs for %q: %w", record.ID, err))
			}
		}
		if record.Check.Reuse && record.Execution != "skipped" {
			checkConsistency(record, planned[i], manifest.Consistent, authorised, report.Interrupted, afterProbe)
		}
		if hasExecutions && record.Execution == "reused" {
			if failure := revalidateSource(evidence, options.Version, state, *record); failure.Class != "" {
				record.SourceInvalid = true
				record.ReuseEligible, record.EvidenceComplete = false, false
				record.Outcome, record.Message = Error, failure.Reason
				record.Warnings = appendWarning(record.Warnings, *failure.Warning)
			}
		}
		report.Results = append(report.Results, record.Result)
		report.Counts.add(record.Outcome)
		switch record.Execution {
		case "executed":
			report.Counts.Executed++
		case "reused":
			report.Counts.Reused++
			report.ReusedRuntimeMS += record.DurationMS
		}
		// Detailed CLI presentation is independent of evidence persistence.
		record.Details, record.Decision = nil, nil
		record.Diagnostic = "" // The authoritative logs already carry the full text.
	}
	report.DurationMS = time.Since(started).Milliseconds()
	manifest.DurationMS, manifest.CompletedAt = report.DurationMS, time.Now().UTC()
	manifest.Warnings = report.Warnings
	if err := publish(dir, manifest); err != nil {
		return report, errors.Join(runnerErr, fmt.Errorf("publish verification evidence: %w", err))
	}
	if hasExecutions {
		for _, record := range manifest.Results {
			if record.Execution == "executed" {
				references.Checks[record.ID] = runID
			}
		}
		if err := writeCurrent(storage, references); err != nil {
			return report, errors.Join(runnerErr, fmt.Errorf("publish current execution references: %w", err))
		}
	}
	return report, runnerErr
}

func openRunLock(dir *os.Root, exclusive bool) (*os.File, error) {
	const name = ".run.lock"
	var file *os.File
	var err error = os.ErrExist
	flags := os.O_RDONLY
	if exclusive {
		flags = os.O_RDWR
		file, err = dir.OpenFile(name, os.O_CREATE|os.O_EXCL|flags, 0600)
	}
	if errors.Is(err, os.ErrExist) {
		info, statErr := dir.Lstat(name)
		if statErr != nil {
			return nil, statErr
		}
		if !info.Mode().IsRegular() {
			return nil, errors.New("the evidence lock must be a regular file")
		}
		if !exclusive {
			file, err = fingerprint.OpenRegular(dir, name, info)
		} else if file, err = dir.OpenFile(name, flags, 0); err == nil {
			actual, statErr := file.Stat()
			if statErr != nil || !os.SameFile(info, actual) {
				file.Close()
				return nil, errors.New("evidence lock changed while opening it")
			}
		}
	}
	if err != nil {
		return nil, err
	}
	if err := lockRun(file, exclusive); err != nil {
		file.Close()
		return nil, errors.New("another verification may be running; retry when evidence storage is available")
	}
	return file, nil
}

func appendWarning(warnings []Warning, warning Warning) []Warning {
	for _, existing := range warnings {
		if existing.Code == warning.Code {
			return warnings
		}
	}
	return append(warnings, warning)
}

func recordChanges(report *Report, before, after projectState) {
	if before.WorkingTree != "" && after.WorkingTree != "" && before.WorkingTree != after.WorkingTree {
		report.Warnings = append(report.Warnings, Warning{"WORKING_TREE_CHANGED", "Working tree identity changed during verification."})
	}
	if before.Configuration != after.Configuration {
		report.Warnings = append(report.Warnings, Warning{"CONFIGURATION_CHANGED", "Configuration changed or became unavailable during verification."})
	}
	if before.Files != after.Files || before.Environment != after.Environment {
		report.Warnings = append(report.Warnings, Warning{"PROJECT_INPUTS_CHANGED", "Declared inputs or environment identity changed during verification."})
	}
}

func reusedRecord(check project.Check, choice decision) executionRecord {
	original := choice.source
	return executionRecord{Check: check, Executable: original.Executable, Logs: original.Logs,
		Result: Result{ID: check.ID, Outcome: Pass, Execution: "reused", EvidenceComplete: true,
			SourceRunID: choice.SourceRunID, ExitCode: original.ExitCode, DurationMS: original.DurationMS,
			StdoutLog: original.StdoutLog, StderrLog: original.StderrLog}}
}

func checkConsistency(record *executionRecord, planned executableIdentity, stable, authorised, interrupted bool, probe executableProbe) {
	final, _, _ := probe(record.Check.Command)
	actual := record.Executable
	record.ExecutableConsistent = actual.Checksum != "" && actual == final && planned == actual
	if !record.ExecutableConsistent && actual.Checksum != "" {
		record.Warnings = append(record.Warnings, Warning{"EXECUTABLE_CHANGED", "Executable identity changed or became unavailable during verification."})
	}
	record.ReuseEligible = stable && record.ExecutableConsistent && authorised && !interrupted && record.EvidenceComplete && record.Outcome == Pass
	if record.Execution == "reused" && !record.ReuseEligible {
		record.Outcome, record.Message = Error, "Original evidence could not be applied to the final verification state. Run verification again."
		record.Warnings = append(record.Warnings, Warning{"REUSE_STATE_UNCERTAIN", record.Message})
	}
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

func runCheck(parent context.Context, root string, dir *os.Root, check project.Check, live *presentation) (executionRecord, error) {
	started := time.Now()
	stamp := started.UTC()
	record := executionRecord{Check: check, StartedAt: &stamp,
		Result: Result{ID: check.ID, Outcome: Error, Execution: "executed"}}
	result := &record.Result
	stdout, stderr, err := openLogs(dir, check.ID, result)
	if err != nil {
		result.Message = "Could not open command logs."
		result.Warnings = append(result.Warnings, Warning{"LOG_STORAGE_FAILED", result.Message})
		return record, fmt.Errorf("create logs for %q: %w", check.ID, err)
	}
	out := logStream{file: stdout, live: live, hash: sha256.New()}
	diagnostics := logStream{file: stderr, live: live, hash: sha256.New()}
	if live != nil {
		live.offer(fmt.Appendf(nil, "\n[%s] %q %q (timeout %ds; directory %q)\n", check.ID, check.Command, check.Args, check.Timeout, root))
	}
	var cmd *exec.Cmd
	var command, capture error
	var truncated bool
	ctx := parent
	executable, resolveErr, identityErr := identifyExecutable(root, check.Command)
	record.Executable = executable
	switch {
	case parent.Err() != nil:
		result.Outcome = Skipped
		result.Message = "Execution was cancelled before this check started."
	case resolveErr != nil:
		result.Message = "Could not resolve the executable: " + resolveErr.Error()
		result.Warnings = append(result.Warnings, Warning{"EXECUTABLE_UNAVAILABLE", "The executable could not be resolved."})
	default:
		if identityErr != nil {
			result.Warnings = append(result.Warnings, Warning{"EXECUTABLE_IDENTITY_UNAVAILABLE", "The selected executable could not be fingerprinted."})
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(parent, time.Duration(check.Timeout)*time.Second)
		defer cancel()
		cmd = exec.Command(executable.Path, check.Args...)
		cmd.Dir = root
		configureProcess(cmd)
		command, capture, truncated = waitForCheck(ctx, cmd, &out, &diagnostics)
		if cmd.ProcessState != nil {
			record.Process = cmd.ProcessState.String()
			if code := cmd.ProcessState.ExitCode(); code >= 0 {
				result.ExitCode = &code
			}
		}
	}

	interrupted := ctx.Err() != nil
	syncErr := errors.Join(stdout.Sync(), stderr.Sync())
	if cmd != nil {
		if ctx.Err() != nil && !interrupted && cmd.Process != nil {
			capture = errors.Join(capture, terminateProcess(cmd))
		}
		result.Outcome, result.Message = classify(parent, ctx, command)
		if truncated {
			warning := Warning{"OUTPUT_DRAIN_INCOMPLETE", "Inherited output pipes did not close before the drain limit; logs may be incomplete."}
			if result.Outcome == Pass {
				result.Outcome = Error
			}
			result.Message = strings.TrimSpace(result.Message + " " + warning.Message)
			result.Warnings = append(result.Warnings, warning)
		}
		if result.Outcome == Cancelled && cmd.Process == nil {
			result.Outcome, result.Message = Skipped, "Execution was cancelled before this check started."
		}
	}
	if result.Outcome == Skipped {
		result.Execution = "skipped"
	}
	var logErr error
	if result.Outcome != Pass && result.Outcome != Skipped {
		result.Diagnostic, logErr = excerpt(stderr)
		if logErr == nil && result.Diagnostic == "" {
			result.Diagnostic, logErr = excerpt(stdout)
		}
	}
	logs, artifactsErr := retainedLogs(dir, &out, &diagnostics, *result)
	record.Logs = logs
	logFailure := errors.Join(capture, out.err, diagnostics.err, logErr, syncErr, artifactsErr, stdout.Close(), stderr.Close())
	finished := time.Now()
	completed := finished.UTC()
	record.CompletedAt = &completed
	result.DurationMS = finished.Sub(started).Milliseconds()
	if logFailure != nil {
		result.Outcome, result.Execution = Error, "executed"
		warning := Warning{"LOG_STORAGE_FAILED", "Could not retain the complete command logs."}
		result.Message = strings.TrimSpace(result.Message + " " + warning.Message)
		result.Warnings = append(result.Warnings, warning)
		return record, fmt.Errorf("store logs for %q: %w", check.ID, logFailure)
	}
	result.EvidenceComplete = !truncated && record.Process != "" && executable.Checksum != "" && !completed.Before(stamp)
	if !result.EvidenceComplete && !truncated && result.Outcome != Skipped {
		result.Warnings = append(result.Warnings, Warning{"EXECUTION_METADATA_INCOMPLETE", "Required process completion metadata is unavailable."})
	}
	return record, nil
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
	name, _, err := executablePath(root, name)
	if err != nil {
		return "", err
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

// executablePath interprets the configured name without consulting PATH,
// PATHEXT or the filesystem. Preserve explicit absolute launch spelling.
func executablePath(root, name string) (path string, explicit bool, err error) {
	if filepath.Base(name) == name && filepath.VolumeName(name) == "" {
		return name, false, nil
	}
	if filepath.IsAbs(name) {
		return name, true, nil
	}
	if filepath.VolumeName(name) != "" || os.IsPathSeparator(name[0]) {
		return "", true, errors.New("use a fully absolute path or a path relative to the repository")
	}
	return filepath.Join(root, name), true, nil
}

type logStream struct {
	file *os.File
	live *presentation
	err  error
	hash hash.Hash
	size int64
}

func (s *logStream) Write(data []byte) (int, error) {
	n, err := s.file.Write(data)
	if s.err == nil {
		s.err = err
	}
	s.hash.Write(data[:n])
	s.size += int64(n)
	s.live.offer(data[:n])
	return n, err
}

func retainedLogs(dir *os.Root, out, diagnostics *logStream, result Result) (*logArtifacts, error) {
	logs := logArtifacts{
		Stdout: artifact{result.StdoutLog, out.size, fmt.Sprintf("%x", out.hash.Sum(nil))},
		Stderr: artifact{result.StderrLog, diagnostics.size, fmt.Sprintf("%x", diagnostics.hash.Sum(nil))},
	}
	for _, stream := range []struct {
		name string
		log  *logStream
	}{{result.StdoutLog, out}, {result.StderrLog, diagnostics}} {
		opened, err := stream.log.file.Stat()
		if err != nil {
			return &logs, err
		}
		info, err := dir.Lstat(stream.name)
		if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, opened) || info.Size() != stream.log.size {
			return &logs, errors.New("an expected log is missing or changed")
		}
	}
	return &logs, nil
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
