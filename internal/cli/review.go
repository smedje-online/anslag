package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/review"
	"github.com/smedje-online/anslag/internal/verification"
)

const reviewHelp = `Usage: anslag review --base <ref> [--verify] [--id <id>] [--assignment <path>]...
       anslag review (--validate <id> | --show <id>)

Prepare, validate or show local review material; no product acceptance is recorded.

  --base <ref>         Compare the explicit Git baseline to the working tree.
  --id <id>            Publish the next revision of a named, baseline-pinned series.
  --assignment <path>  Record a repository-relative assignment file (repeatable).
  --verify             Execute or reuse checks with existing authorisation.
  --validate <id>      Check material and current candidate without running checks.
  --show <id>          Display historical results without inspecting the candidate.
  --json               Show the result as JSON.
  --verbose            Include full IDs, changed paths and detailed references.
  --help               Show this help.
`

type reviewOptions struct {
	base, id, show, check string
	assignments           []string
	verify                bool
}

func (o *reviewOptions) set(flag, value string) string {
	var field *string
	switch flag {
	case "--base":
		field = &o.base
	case "--id":
		field = &o.id
	case "--show":
		field = &o.show
	case "--validate":
		field = &o.check
	case "--assignment":
		o.assignments = append(o.assignments, value)
		return ""
	}
	if *field != "" {
		return flag + " can be supplied only once. Run anslag review --help."
	}
	*field = value
	return ""
}

func (o reviewOptions) validate(selected, help bool) string {
	preparation := o.base != "" || o.id != "" || o.verify || len(o.assignments) != 0
	reading := o.show != "" || o.check != ""
	switch {
	case !selected && (preparation || reading):
		return "Review options require the review command. Run anslag review --help."
	case !selected:
		return ""
	case o.show != "" && o.check != "" || preparation && reading:
		return "Use --base, --validate or --show as separate review modes. Run anslag review --help."
	case o.base == "" && !reading && (preparation || !help):
		return "Specify --base, --validate or --show. Run anslag review --help."
	case o.id != "" && !review.ValidSeries(o.id):
		return "Invalid series ID: use up to 64 ASCII letters, digits, hyphens or underscores, starting with a letter or digit. The review- prefix is reserved for exact IDs."
	case o.show != "" && !review.ValidReference(o.show) || o.check != "" && !review.ValidReference(o.check):
		return "Invalid review reference: use a series name or the full exact review ID."
	default:
		return ""
	}
}

type reviewResult struct {
	Mode      string                       `json:"mode"`
	Integrity string                       `json:"integrity"`
	Material  string                       `json:"material,omitempty"`
	Summary   *review.Summary              `json:"review,omitempty"`
	Manifest  *review.Manifest             `json:"manifest,omitempty"`
	Changes   *review.Changes              `json:"paths,omitempty"`
	Evidence  *verification.ReviewEvidence `json:"verification,omitempty"`
	delivery  review.Delivery
}

func runReview(ctx context.Context, inv invocation) (any, *commandError) {
	root, failure := repositoryRoot()
	if failure != nil {
		return nil, failure
	}
	o := inv.review
	result := reviewResult{Mode: "prepare", Integrity: "valid"}
	var data review.Delivery
	var err error
	if o.show != "" {
		result.Mode, result.Integrity = "historical", "historical"
		data, err = review.Read(version, root, o.show, false, inv.verbose)
	} else if o.check != "" {
		result.Mode = "validate"
		data, err = review.Read(version, root, o.check, true, inv.verbose)
	} else {
		request := review.Request{Base: o.base, Series: o.id, Assignments: o.assignments}
		if o.verify {
			request.Verify = func() (string, error) {
				quiet := inv
				quiet.verbose = false
				report, verifyFailure := verifyAtRoot(ctx, quiet, root, nil, nil, false)
				if verifyFailure != nil {
					failure = verifyFailure
					if verifyFailure.ExitCode == 2 || report == nil || report.(verification.Report).RunID == "" {
						return "", errors.New(verifyFailure.Message)
					}
				}
				if report != nil {
					return report.(verification.Report).RunID, nil
				}
				return "", nil
			}
		}
		data, err = review.Prepare(ctx, version, root, request)
	}
	if err != nil {
		var reviewProblem *review.Problem
		var gitProblem *gitrepo.Problem
		switch {
		case errors.As(err, &reviewProblem):
			failure = &commandError{reviewProblem.Code, reviewProblem.Error()}
		case errors.As(err, &gitProblem):
			failure = statusError(err)
		case failure == nil:
			failure = &commandError{3, err.Error()}
		}
		result.Integrity = "invalid"
	}
	if !data.CreatedAt.IsZero() {
		result.delivery = data
		result.Material = data.Directory()
		result.Evidence = data.Observation
		if inv.verbose {
			result.Manifest, result.Changes = &data.Manifest, &data.Changes
		} else {
			result.Summary = &data.Summary
		}
		return result, failure
	}
	if data.Verification.Invalid() {
		result.Evidence = &data.Verification
		return result, failure
	}
	return nil, failure
}

func writeReview(out io.Writer, result reviewResult, verbose bool) {
	if result.Evidence != nil && result.Material == "" {
		review.WriteEvidence(out, *result.Evidence)
		return
	}
	if result.Mode == "historical" {
		fmt.Fprint(out, "Historical review — recorded at preparation; current candidate not revalidated.\n\n")
		// summary.md is the published text enclosed in a Markdown fence.
		text := strings.TrimPrefix(result.delivery.Historical, "# Review material\n\n```text\n")
		fmt.Fprint(out, strings.TrimSuffix(text, "```\n"))
	} else {
		summary := result.delivery.Summary
		if result.Evidence != nil {
			summary.Verification = *result.Evidence
		}
		review.WriteSummary(out, summary, result.Integrity)
	}
	if verbose {
		review.WriteDetails(out, result.delivery)
	}
	if result.Material != result.delivery.Summary.Directory() {
		fmt.Fprintf(out, "\nRegistered material awaiting its final directory rename: %s\n", result.Material)
	}
}
