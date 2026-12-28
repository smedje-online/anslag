package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/project"
	"github.com/smedje-online/anslag/internal/verification"
)

type configurationState struct {
	Validation string `json:"configuration_state"`
	Trust      string `json:"trust_state"`
}

type detailedStatus struct {
	gitrepo.Status
	configurationState
	TrustError string `json:"trust_error,omitempty"`
}

type compactStatus struct {
	gitrepo.Summary
	configurationState
}

func inspectStatus(inv invocation) (any, *commandError) {
	status, err := gitrepo.Inspect()
	if err != nil {
		return nil, statusError(err)
	}
	data := detailedStatus{Status: status, configurationState: configurationState{"missing", "not_applicable"}}
	root, err := project.CanonicalRoot(status.Root)
	if err != nil {
		return nil, &commandError{1, "Could not resolve the repository root: " + err.Error()}
	}
	cfg, err := project.Load(root)
	var failure *commandError
	switch {
	case errors.Is(err, project.ErrMissing):
		data.Configuration = false
	case err != nil:
		data.Validation = "invalid"
		failure = &commandError{2, err.Error()}
	default:
		data.Configuration = true
		data.Validation = "valid"
		data.Trust, _, failure = trustState(root, cfg.Checksum)
		if failure != nil {
			data.TrustError = failure.Message
			failure = nil // Repository status is still available.
		}
	}
	if inv.json && !inv.verbose {
		return compactStatus{data.Summary, data.configurationState}, failure
	}
	return data, failure
}

type trustList struct {
	Records []project.TrustRecord `json:"records"`
}

type trustChange struct {
	Root  string `json:"root"`
	State string `json:"trust_state"`
}

func manageTrust(ctx context.Context, inv invocation, stdin io.Reader, stderr io.Writer, interactive bool) (any, *commandError) {
	if inv.list {
		store, err := project.UserStore("")
		if err != nil {
			return nil, trustError(err)
		}
		records, err := store.List()
		if err != nil {
			return nil, trustError(err)
		}
		return trustList{records}, nil
	}
	root, failure := repositoryRoot()
	if failure != nil {
		return nil, failure
	}
	store, err := project.UserStore(root)
	if err != nil {
		return nil, trustError(err)
	}
	if inv.revoke {
		if err := store.Revoke(root); err != nil {
			return nil, trustError(err)
		}
		return trustChange{root, "untrusted"}, nil
	}
	cfg, err := project.Load(root)
	if err != nil {
		return nil, &commandError{2, err.Error()}
	}
	state, err := store.State(root, cfg.Checksum)
	if err != nil {
		return nil, trustError(err)
	}
	if !interactive {
		return nil, &commandError{2, "Run anslag trust in an interactive terminal to authorise this configuration."}
	}
	if failure := approve(ctx, stdin, stderr, root, cfg, state, store); failure != nil {
		return nil, failure
	}
	return trustChange{root, "authorised"}, nil
}

func verify(ctx context.Context, inv invocation, stdin io.Reader, stderr io.Writer, interactive bool) (any, *commandError) {
	root, failure := repositoryRoot()
	if failure != nil {
		return nil, failure
	}
	cfg, err := project.Load(root)
	if err != nil {
		return nil, &commandError{2, err.Error()}
	}
	checks := cfg.Checks
	if inv.only != "" {
		checks = nil
		for _, check := range cfg.Checks {
			if check.ID == inv.only {
				checks = []project.Check{check}
				break
			}
		}
		if len(checks) == 0 {
			return nil, &commandError{2, fmt.Sprintf("Unknown verification ID %q. Check anslag.yaml.", inv.only)}
		}
	}
	if !inv.trustOnce {
		state, store, failure := trustState(root, cfg.Checksum)
		if failure != nil {
			return nil, failure
		}
		if state != "authorised" {
			if inv.json || !interactive {
				return nil, &commandError{2, trustExplanation(state) + " Run anslag trust interactively or use explicit --trust-once authority."}
			}
			if failure := approve(ctx, stdin, stderr, root, cfg, state, store); failure != nil {
				return nil, failure
			}
		}
	}
	if failure := unchanged(root, cfg); failure != nil {
		return nil, failure
	}
	var live io.Writer
	if inv.verbose && !inv.json {
		live = stderr
	}
	report, err := verification.Run(ctx, root, checks, inv.verbose, live)
	if err != nil {
		return report, &commandError{3, err.Error()}
	}
	if report.LiveError != "" && report.Counts.Cancelled+report.Counts.Skipped == 0 {
		return report, &commandError{3, report.LiveError}
	}
	if report.Counts.Passed != report.Counts.Selected {
		return report, &commandError{1, "Not all selected verifications passed."}
	}
	return report, nil
}

func repositoryRoot() (string, *commandError) {
	root, err := gitrepo.DiscoverRoot()
	if err != nil {
		return "", statusError(err)
	}
	canonical, err := project.CanonicalRoot(root)
	if err != nil {
		return "", &commandError{1, "Could not resolve the repository root: " + err.Error()}
	}
	return canonical, nil
}

func trustError(err error) *commandError {
	return &commandError{2, "Trust storage is unavailable: " + err.Error()}
}

func trustState(root, checksum string) (string, project.Store, *commandError) {
	store, err := project.UserStore(root)
	if err != nil {
		return "unavailable", store, trustError(err)
	}
	state, err := store.State(root, checksum)
	if err != nil {
		return state, store, trustError(err)
	}
	return state, store, nil
}

func trustExplanation(state string) string {
	switch state {
	case "outdated":
		return "Authorisation is outdated because anslag.yaml changed."
	case "authorised":
		return "This configuration is already authorised."
	default:
		return "No authorisation exists for this configuration."
	}
}

func unchanged(root string, approved project.Config) *commandError {
	current, err := project.Load(root)
	if err != nil || current.Checksum != approved.Checksum {
		return &commandError{2, "anslag.yaml changed or became unreadable. Review the current configuration and try again."}
	}
	return nil
}

func approve(ctx context.Context, stdin io.Reader, stderr io.Writer, root string, cfg project.Config, state string, store project.Store) *commandError {
	var prompt bytes.Buffer
	fmt.Fprintf(&prompt, "%s\nRepository: %q\nConfiguration SHA-256: %s\n", trustExplanation(state), root, cfg.Checksum)
	for _, check := range cfg.Checks {
		fmt.Fprintf(&prompt, "  %s  %q %q (timeout %ds)\n", check.ID, check.Command, check.Args, check.Timeout)
	}
	fmt.Fprintln(&prompt, "These commands can execute changed project code. Authorise this configuration? [y/N]")
	if _, err := prompt.WriteTo(stderr); err != nil {
		return &commandError{3, "Could not display the authorisation prompt."}
	}
	answer := make(chan string, 1)
	go func() {
		line, err := bufio.NewReaderSize(stdin, 1024).ReadSlice('\n')
		if err != nil {
			answer <- ""
			return
		}
		answer <- strings.ToLower(strings.TrimSpace(string(line)))
	}()
	select {
	case <-ctx.Done():
		return &commandError{1, "Authorisation was cancelled."}
	case value := <-answer:
		if ctx.Err() != nil {
			return &commandError{1, "Authorisation was cancelled."}
		}
		if value != "y" && value != "yes" {
			return &commandError{2, "Authorisation was declined. No new trust was recorded."}
		}
	}
	if failure := unchanged(root, cfg); failure != nil {
		return failure
	}
	if ctx.Err() != nil {
		return &commandError{1, "Authorisation was cancelled."}
	}
	if err := store.Authorise(root, cfg.Checksum); err != nil {
		return trustError(err)
	}
	return nil
}
