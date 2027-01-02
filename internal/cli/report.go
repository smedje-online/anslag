package cli

import (
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/smedje-online/anslag/internal/verification"
)

func writeOperation(out io.Writer, data any, verbose bool) {
	switch data := data.(type) {
	case detailedStatus:
		writeStatus(out, data, verbose)
	case trustList:
		fmt.Fprintln(out, "Authorised repositories")
		if len(data.Records) == 0 {
			fmt.Fprintln(out, "  None")
		}
		for _, record := range data.Records {
			fmt.Fprintf(out, "  %q  %s  %s\n", record.Root, record.Checksum, record.AuthorisedAt.Format(time.RFC3339))
		}
	case trustChange:
		if data.State == "authorised" {
			fmt.Fprintf(out, "Authorised the configuration for %q.\n", data.Root)
		} else {
			fmt.Fprintf(out, "Removed any authorisation for %q.\n", data.Root)
		}
	case verification.Report:
		writeVerification(out, data, verbose)
	case reviewResult:
		writeReview(out, data, verbose)
	}
}

func writeVerification(out io.Writer, report verification.Report, verbose bool) {
	fmt.Fprint(out, "Verification\n\n")
	for _, check := range report.Results {
		fmt.Fprintf(out, "  %-12s %-10s %s", check.ID, check.Outcome, check.Execution)
		if check.Execution == "executed" {
			fmt.Fprintf(out, "  %.2fs", float64(check.DurationMS)/1000)
		}
		fmt.Fprintln(out)
		if verbose && check.Decision != nil {
			fmt.Fprintf(out, "    %s: %s\n", check.Decision.Class, display(check.Decision.Reason))
		}
		for _, warning := range check.Warnings {
			if !strings.Contains(check.Message, warning.Message) &&
				(!verbose || check.Decision == nil || warning.Message != check.Decision.Reason) {
				fmt.Fprintf(out, "    Warning: %s\n", display(warning.Message))
			}
		}
	}
	fmt.Fprintf(out, "\n%-14s%d/%d\n", "Passed", report.Counts.Passed, report.Counts.Selected)
	fmt.Fprintf(out, "%-14s%d\n%-14s%d\n", "Executed", report.Counts.Executed, "Reused", report.Counts.Reused)
	if unsuccessful := report.Counts.Selected - report.Counts.Passed; unsuccessful != 0 {
		fmt.Fprintf(out, "%-14s%d\n", "Unsuccessful", unsuccessful)
	}
	fmt.Fprintf(out, "%-14s%.2fs\n", "Duration", float64(report.DurationMS)/1000)
	if report.Counts.Reused != 0 {
		fmt.Fprintf(out, "Reused runtime  %.2fs\n", float64(report.ReusedRuntimeMS)/1000)
	}
	for _, warning := range report.Warnings {
		if warning.Code != "LIVE_OUTPUT_INCOMPLETE" {
			fmt.Fprintf(out, "Warning: %s\n", display(warning.Message))
		}
	}
	if report.LiveError != "" {
		fmt.Fprintf(out, "\n%s\nLogs: %s\n", display(strings.ReplaceAll(report.LiveError, "\n", "; ")), report.EvidenceDirectory)
	}
	if report.Counts.Passed == report.Counts.Selected || len(report.Results) == 0 {
		return
	}
	fmt.Fprintln(out, "\nFailures")
	for _, check := range report.Results {
		if check.Outcome == verification.Pass {
			continue
		}
		fmt.Fprintf(out, "  %-12s %s\n", check.ID, display(check.Message))
		dir := report.EvidenceDirectory
		if check.SourceRunID != "" {
			dir = path.Join(path.Dir(dir), check.SourceRunID)
		}
		if check.StdoutLog != "" {
			fmt.Fprintf(out, "    stdout: %s\n", path.Join(dir, check.StdoutLog))
		}
		if check.StderrLog != "" {
			fmt.Fprintf(out, "    stderr: %s\n", path.Join(dir, check.StderrLog))
		}
		if check.Diagnostic != "" {
			fmt.Fprintln(out, check.Diagnostic)
		}
	}
}
