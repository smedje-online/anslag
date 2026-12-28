package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"

	"github.com/smedje-online/anslag/internal/gitrepo"
)

const (
	version       = "0.1.0-dev"
	schemaVersion = 1
)

const rootHelp = `Usage: anslag [--help] [--json] <command>

Commands:
  version  Show the Anslag version.
  status   Show the status of a local Git working tree.

Run anslag <command> --help for more information.
`

const versionHelp = `Usage: anslag version [--help] [--json]

  --help  Show this help.
  --json  Show the result as JSON.
`

const statusHelp = `Usage: anslag status [--help] [--json] [--verbose]

Show Git changes and whether anslag.yaml exists at the repository root.

  --help     Show this help.
  --json     Show the result as JSON.
  --verbose  Include the root and changed paths; show the full revision in text.
`

type invocation struct {
	command string
	json    bool
	help    bool
	verbose bool
}

func parse(args []string) (invocation, string) {
	inv := invocation{command: "anslag"}
	// Identify the output mode even if an earlier argument is invalid.
	for _, arg := range args {
		switch arg {
		case "--json":
			inv.json = true
		case "--help":
			inv.help = true
		case "--verbose":
			inv.verbose = true
		}
	}

	var problem string
	for _, arg := range args {
		switch {
		case arg == "--json" || arg == "--help" || arg == "--verbose":
		case (arg == "version" || arg == "status") && inv.command == "anslag":
			inv.command = arg
		default:
			if problem == "" {
				problem = "Unknown command or invalid argument. Run anslag --help or use the command's --help."
			}
		}
	}
	if problem == "" && inv.verbose && inv.command != "status" {
		problem = "--verbose is only supported for status. Run anslag status --help."
	}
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
	inv, problem := parse(args)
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
		}
		out.Data = helpResult{text}
	case inv.command == "version":
		out.Data = versionResult{version}
	case inv.command == "status":
		status, err := gitrepo.Inspect()
		switch {
		case err != nil:
			out.Error = statusError(err)
		case inv.json && !inv.verbose:
			out.Data = status.Summary
		default:
			out.Data = status
		}
	}

	out.OK = out.Error == nil
	if !out.OK && !inv.json {
		fmt.Fprintln(stderr, "Error:", out.Error.Message)
		return out.Error.ExitCode
	}

	var body bytes.Buffer
	if inv.json {
		encoder := json.NewEncoder(&body)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(out); err != nil {
			fmt.Fprintln(stderr, "Error: Could not encode the JSON result.")
			return 3
		}
	} else {
		switch data := out.Data.(type) {
		case helpResult:
			body.WriteString(data.Help)
		case versionResult:
			fmt.Fprintln(&body, "anslag", data.Version)
		case gitrepo.Status:
			writeStatus(&body, data, inv.verbose)
		}
	}
	if _, err := body.WriteTo(stdout); err != nil {
		fmt.Fprintln(stderr, "Error: Could not write the result.")
		return 3
	}
	if out.Error != nil {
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

func writeStatus(out io.Writer, status gitrepo.Status, verbose bool) {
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
	if verbose || !status.Clean {
		fmt.Fprintln(out)
	}
	fmt.Fprintf(out, "%-15s%s\n", "Configuration", config)
}

func display(text string) string {
	quoted := strconv.Quote(text)
	if quoted[1:len(quoted)-1] == text {
		return text
	}
	return quoted
}
