package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/verification"
)

const (
	version       = "0.1.0-dev"
	schemaVersion = 1
)

const rootHelp = `Usage: anslag [--help] [--json] <command>

Commands:
  version  Show the Anslag version.
  status   Show the status of a local Git working tree.
  trust    Manage authorisation for project verification.
  verify   Run authorised project verification commands.
  review   Prepare, validate or show local review material.

Run anslag <command> --help for more information.
`

const versionHelp = `Usage: anslag version [--help] [--json]

  --help  Show this help.
  --json  Show the result as JSON.
`

const statusHelp = `Usage: anslag status [--help] [--json] [--verbose]

Show Git changes, configuration, verification authorisation and evidence availability.

  --help     Show this help.
  --json     Show the result as JSON.
  --verbose  Include changed paths and individual evidence decisions.
`

const trustHelp = `Usage: anslag trust [--help]
       anslag trust (--list | --revoke) [--json]

  --list    List locally recorded authorisations.
  --revoke  Remove authorisation for the current repository.
  --json    Show a list or revocation result as JSON.

Without options, display and confirm the current configuration interactively.
`

const verifyHelp = `Usage: anslag verify [--only <id>] [--force] [--trust-once] [--json] [--verbose] [--help]

Execute or reuse authorised checks from anslag.yaml in configuration order.

  --only <id>  Run only the check with the given ID.
  --force      Bypass Anslag evidence reuse; project tool caches still apply.
  --trust-once Explicitly authorise the current configuration for this run only.
  --json       Show a JSON result without prompting or streaming command output.
  --verbose    Stream command output in text mode; add execution details in JSON.
`

type invocation struct {
	command   string
	json      bool
	help      bool
	verbose   bool
	list      bool
	revoke    bool
	trustOnce bool
	force     bool
	only      string
	review    reviewOptions
}

func parse(args []string) (invocation, string) {
	inv := invocation{command: "anslag"}
	var problem string
	setProblem := func(message string) {
		if problem == "" {
			problem = message
		}
	}
	onlySet := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--json":
			inv.json = true
		case arg == "--help":
			inv.help = true
		case arg == "--verbose":
			inv.verbose = true
		case arg == "--list":
			inv.list = true
		case arg == "--revoke":
			inv.revoke = true
		case arg == "--trust-once":
			inv.trustOnce = true
		case arg == "--force":
			inv.force = true
		case arg == "--verify":
			inv.review.verify = true
		case arg == "--base" || arg == "--id" || arg == "--assignment" || arg == "--show" || arg == "--validate":
			if i+1 == len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--") {
				setProblem(arg + " requires a value. Run anslag review --help.")
				continue
			}
			i++
			setProblem(inv.review.set(arg, args[i]))
		case arg == "--only" || strings.HasPrefix(arg, "--only="):
			if onlySet {
				setProblem("--only can be supplied only once. Run anslag verify --help.")
			}
			onlySet = true
			if arg != "--only" {
				inv.only = strings.TrimPrefix(arg, "--only=")
			} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				inv.only = args[i]
			}
			if inv.only == "" {
				setProblem("--only requires a verification ID. Run anslag verify --help.")
			}
		case (arg == "version" || arg == "status" || arg == "verify" || arg == "trust" || arg == "review") && inv.command == "anslag":
			inv.command = arg
		default:
			setProblem("Unknown command or invalid argument. Run anslag --help or use the command's --help.")
		}
	}
	switch {
	case inv.verbose && inv.command != "status" && inv.command != "verify" && inv.command != "review":
		setProblem("--verbose is only supported for status, verify and review. Run anslag --help.")
	case (onlySet || inv.trustOnce || inv.force) && inv.command != "verify":
		setProblem("--only, --force and --trust-once are only supported for verify. Run anslag verify --help.")
	case (inv.list || inv.revoke) && inv.command != "trust":
		setProblem("--list and --revoke are only supported for trust. Run anslag trust --help.")
	case inv.list && inv.revoke:
		setProblem("--list and --revoke cannot be combined. Run anslag trust --help.")
	case inv.command == "trust" && inv.json && !inv.help && !inv.list && !inv.revoke:
		setProblem("Granting persistent trust requires an interactive text invocation. Run anslag trust --help.")
	}
	setProblem(inv.review.validate(inv.command == "review", inv.help))
	inv.help = inv.help || inv.command == "anslag"
	return inv, problem
}

type result struct {
	SchemaVersion int           `json:"schema_version"`
	Command       string        `json:"command"`
	OK            bool          `json:"ok"`
	Data          any           `json:"data,omitempty"`
	Error         *commandError `json:"error,omitempty"`
}

type commandError struct {
	ExitCode int    `json:"exit_code"`
	Message  string `json:"message"`
}

type helpResult struct {
	Help string `json:"help"`
}

type versionResult struct {
	Version string `json:"version"`
}

func Run(args []string, stdout, stderr io.Writer) int {
	return run(context.Background(), args, nil, stdout, stderr, false)
}

func RunTerminal(ctx context.Context, args []string, stdin, stdout, stderr *os.File) int {
	return run(ctx, args, stdin, stdout, stderr, isTerminal(stdin) && isTerminal(stderr))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, interactive bool) int {
	inv, problem := parse(args)
	write := func(destination io.Writer, data []byte) error {
		if file, ok := destination.(*os.File); ok && inv.command == "verify" && inv.verbose && !inv.json {
			return verification.WriteFinalOutput(file, data)
		}
		n, err := destination.Write(data)
		if n != len(data) && err == nil {
			return io.ErrShortWrite
		}
		return err
	}
	diagnose := func(message string) {
		_ = write(stderr, []byte("Error: "+message+"\n"))
	}
	out := result{SchemaVersion: schemaVersion, Command: inv.command}
	switch {
	case problem != "":
		out.Error = &commandError{2, problem}
	case inv.help:
		text := rootHelp
		switch inv.command {
		case "status":
			text = statusHelp
		case "version":
			text = versionHelp
		case "trust":
			text = trustHelp
		case "verify":
			text = verifyHelp
		case "review":
			text = reviewHelp
		}
		out.Data = helpResult{text}
	case inv.command == "version":
		out.Data = versionResult{version}
	case inv.command == "status":
		out.Data, out.Error = inspectStatus(inv)
	case inv.command == "trust":
		out.Data, out.Error = manageTrust(ctx, inv, stdin, stderr, interactive)
	case inv.command == "verify":
		out.Data, out.Error = verify(ctx, inv, stdin, stderr, interactive)
	case inv.command == "review":
		out.Data, out.Error = runReview(ctx, inv)
	}

	out.OK = out.Error == nil
	if !out.OK && !inv.json && out.Data == nil {
		diagnose(out.Error.Message)
		return out.Error.ExitCode
	}

	var body bytes.Buffer
	if inv.json {
		encoder := json.NewEncoder(&body)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(out); err != nil {
			diagnose("Could not encode the JSON result.")
			return 3
		}
	} else {
		switch data := out.Data.(type) {
		case helpResult:
			body.WriteString(data.Help)
		case versionResult:
			fmt.Fprintln(&body, "anslag", data.Version)
		default:
			writeOperation(&body, data, inv.verbose)
		}
	}
	report, _ := out.Data.(verification.Report)
	if err := write(stdout, body.Bytes()); err != nil {
		if report.LiveError == "" {
			diagnose("Could not write the result.")
		}
		if report.Counts.Cancelled+report.Counts.Skipped != 0 && out.Error != nil && out.Error.ExitCode == 1 {
			return 1
		}
		return 3
	}
	if out.Error != nil {
		if !inv.json && report.LiveError == "" {
			diagnose(out.Error.Message)
		}
		return out.Error.ExitCode
	}
	return 0
}

func statusError(err error) *commandError {
	var problem *gitrepo.Problem
	if !errors.As(err, &problem) {
		return &commandError{3, "An internal error occurred while inspecting the Git working tree."}
	}
	code := 1
	switch problem.Kind {
	case gitrepo.Prerequisite:
		code = 2
	case gitrepo.Internal:
		code = 3
	}
	return &commandError{code, problem.Message}
}

func writeStatus(out io.Writer, status detailedStatus, verbose bool) {
	fmt.Fprintf(out, "%-15s%s\n", "Repository", display(status.Name))
	if verbose {
		fmt.Fprintf(out, "%-15s%s\n", "Root", display(status.Root))
	}
	branch := "(detached HEAD)"
	if status.Branch != nil {
		branch = display(*status.Branch)
	}
	revision := "(no commits)"
	if verbose && status.Head != nil {
		revision = *status.Head
	} else if status.ShortHead != nil {
		revision = *status.ShortHead
	}
	tree := "clean"
	if !status.Clean {
		tree = "dirty"
	}
	fmt.Fprintf(out, "%-15s%s\n%-15s%s\n%-15s%s\n", "Branch", branch, "Revision", revision, "Working tree", tree)

	counts := status.Counts
	if verbose || !status.Clean {
		fmt.Fprintln(out, "\nChanges")
		for _, change := range []struct {
			label string
			count int
		}{
			{"Added", counts.Added},
			{"Modified", counts.Modified},
			{"Deleted", counts.Deleted},
			{"Untracked", counts.Untracked},
			{"Renamed", counts.Renamed},
			{"Copied", counts.Copied},
			{"Type changed", counts.TypeChanged},
			{"Conflicts", counts.Conflicts},
		} {
			if verbose || change.count != 0 {
				fmt.Fprintf(out, "  %-13s%d\n", change.label, change.count)
			}
		}
	}
	if verbose {
		fmt.Fprintf(out, "\nStaging\n  %-13s%d\n  %-13s%d\n", "Staged", counts.Staged, "Unstaged", counts.Unstaged)
	}
	if verbose && len(status.Changes) != 0 {
		fmt.Fprintln(out, "\nPaths (index / working tree)")
		for _, change := range status.Changes {
			path := strconv.Quote(change.Path)
			if change.OriginalPath != "" {
				path = strconv.Quote(change.OriginalPath) + " -> " + path
			}
			fmt.Fprintf(out, "  %s  %s\n", change.Code, path)
		}
	}
	config := "not found"
	if status.Configuration {
		config = "found"
	}
	switch status.Validation {
	case "invalid":
		config = "invalid"
	case "valid":
		config = "valid"
	}
	if verbose || !status.Clean {
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "%-15s%s\n", "Configuration", config)
	if status.Validation != "missing" {
		fmt.Fprintf(out, "%-15s%s\n", "Authorisation", strings.ReplaceAll(status.Trust, "_", " "))
	}
	if verbose && status.TrustError != "" {
		fmt.Fprintf(out, "%-15s%s\n", "Trust error", display(status.TrustError))
	}
	if status.Evidence != nil {
		fmt.Fprintf(out, "%-15s%d/%d reusable\n", "Evidence", status.Evidence.Reusable, status.Evidence.Selected)
		for _, check := range status.Evidence.Checks {
			fmt.Fprintf(out, "  %-12s %-11s %s\n", check.ID, check.Class, display(check.Reason))
		}
	}
}

func display(text string) string {
	quoted := strconv.Quote(text)
	if quoted[1:len(quoted)-1] == text {
		return text
	}
	return quoted
}
