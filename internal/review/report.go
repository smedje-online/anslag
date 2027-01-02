package review

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/verification"
)

func markdownSummary(s Summary) string {
	var out strings.Builder
	fmt.Fprint(&out, "# Review material\n\n```text\n")
	WriteSummary(&out, s, "valid")
	fmt.Fprintln(&out, "```")
	return out.String()
}

func WriteEvidence(out io.Writer, evidence verification.ReviewEvidence) {
	fmt.Fprintln(out, "\nVerification")
	if evidence.State != "available" {
		fmt.Fprintf(out, "  %s: %s\n", evidence.State, printable(evidence.Reason))
	}
	for _, check := range evidence.Checks {
		outcome := string(check.Outcome)
		switch {
		case outcome != "":
		case check.RunID == "":
			outcome = "MISSING"
		case check.Integrity == "unavailable":
			outcome = "INCOMPLETE"
		default:
			outcome = "UNAVAILABLE"
		}
		fmt.Fprintf(out, "  %-12s %-11s %s", check.ID, outcome, check.Execution)
		if check.Applicability != "applicable" {
			fmt.Fprintf(out, "  %s applicability", check.Applicability)
		}
		if !check.Complete && check.Outcome != "" {
			fmt.Fprint(out, "  incomplete")
		}
		if check.Integrity == "invalid" {
			fmt.Fprint(out, "  invalid integrity")
		}
		fmt.Fprintln(out)
		if check.Reason != "" {
			fmt.Fprintf(out, "    %s\n", printable(check.Reason))
		}
	}
}

func WriteSummary(out io.Writer, s Summary, integrity string) {
	write := func(label, value string) { fmt.Fprintf(out, "%-16s%s\n", label, value) }
	name := s.Series
	if name == "" {
		name = printable(s.Repository)
	}
	write("Review", name)
	if s.Revision != nil {
		write("Revision", fmt.Sprintf("R%d", *s.Revision))
	}
	write("Review ID", s.ID)
	write("Baseline", s.Baseline[:7])
	write("Candidate", s.WorkingTree)
	write("Changes", formatStats(s.Complete))
	if s.Incremental != nil {
		write(fmt.Sprintf("Since R%d", *s.Revision-1), formatStats(*s.Incremental))
	}
	WriteEvidence(out, s.Verification)
	fmt.Fprintln(out)
	write("Integrity", integrity)
	write("Material", s.Directory())
}

func formatStats(stats gitrepo.DiffStats) string {
	text := fmt.Sprintf("%d files (+%d -%d)", stats.Files, stats.Added, stats.Deleted)
	if stats.Binary != 0 {
		text += fmt.Sprintf(", %d binary", stats.Binary)
	}
	return text
}

func WriteDetails(out io.Writer, d Delivery) {
	fmt.Fprintf(out, "\nRepository root: %q\nFull baseline:   %s (from %q)\nCandidate HEAD:  %s\nCandidate tree:  %s\nCreated:         %s\n",
		d.Root, d.Baseline, d.BaselineRef, d.Head, d.CandidateTree, d.CreatedAt.Format("2006-01-02T15:04:05.999999999Z07:00"))
	if d.Previous != nil {
		fmt.Fprintf(out, "Previous review: %s (%s)\n", d.Previous.ID, d.Previous.Checksum)
	}
	for _, a := range d.Assignments {
		fmt.Fprintf(out, "Assignment:      %q (%s)\n", a.Path, a.Checksum)
	}
	for _, check := range d.Verification.Checks {
		if check.RunID != "" {
			fmt.Fprintf(out, "Evidence %s:     %s\n", check.ID, check.RunID)
		}
		if check.SourceRunID != "" {
			fmt.Fprintf(out, "  Original:      %s\n", check.SourceRunID)
		}
	}
	writePaths(out, "Complete paths", d.Changes.Complete)
	if d.Changes.Incremental != nil {
		writePaths(out, "Incremental paths", *d.Changes.Incremental)
	}
}

func writePaths(out io.Writer, label string, files []gitrepo.DiffFile) {
	if len(files) == 0 {
		return
	}
	fmt.Fprintln(out, "\n"+label)
	for _, file := range files {
		changes := fmt.Sprintf("+%d -%d", file.Added, file.Deleted)
		if file.Binary {
			changes = "binary"
		}
		fmt.Fprintf(out, "  %q", file.Path)
		if file.Classification != "" {
			fmt.Fprintf(out, "  %s", file.Classification)
		}
		fmt.Fprintf(out, "  %s", changes)
		if file.PathBase64 != "" {
			fmt.Fprintf(out, "  (base64: %s)", file.PathBase64)
		}
		fmt.Fprintln(out)
	}
}

func printable(text string) string {
	quoted := strconv.Quote(text)
	if quoted[1:len(quoted)-1] == text {
		return text
	}
	return quoted
}
