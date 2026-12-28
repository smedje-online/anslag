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
		writeVerification(out, data)
	}
}

func writeVerification(out io.Writer, report verification.Report) {
	fmt.Fprint(out, "Verification\n\n")
	for _, check := range report.Results {
		fmt.Fprintf(out, "  %-12s %-10s %.2fs\n", check.ID, check.Outcome, float64(check.DurationMS)/1000)
	}
	fmt.Fprintf(out, "\n%-14s%d/%d\n", "Passed", report.Counts.Passed, report.Counts.Selected)
	if unsuccessful := report.Counts.Selected - report.Counts.Passed; unsuccessful != 0 {
		fmt.Fprintf(out, "%-14s%d\n", "Unsuccessful", unsuccessful)
	}
	fmt.Fprintf(out, "%-14s%.2fs\n", "Duration", float64(report.DurationMS)/1000)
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
		if check.StdoutLog != "" {
			fmt.Fprintf(out, "    stdout: %s\n", path.Join(report.EvidenceDirectory, check.StdoutLog))
		}
		if check.StderrLog != "" {
			fmt.Fprintf(out, "    stderr: %s\n", path.Join(report.EvidenceDirectory, check.StderrLog))
		}
		if check.Diagnostic != "" {
			fmt.Fprintln(out, check.Diagnostic)
		}
	}
}
