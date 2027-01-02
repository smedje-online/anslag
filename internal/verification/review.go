package verification

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/project"
)

type ReviewEvidence struct {
	State  string        `json:"state"`
	Reason string        `json:"reason,omitempty"`
	RunID  string        `json:"unpublished_run_id,omitempty"`
	Checks []ReviewCheck `json:"checks"`
}

type ReviewCheck struct {
	ID            string  `json:"id"`
	Outcome       Outcome `json:"outcome,omitempty"`
	Execution     string  `json:"execution,omitempty"`
	Applicability string  `json:"applicability"`
	Integrity     string  `json:"integrity"`
	Complete      bool    `json:"complete"`
	Reason        string  `json:"reason,omitempty"`
	RunID         string  `json:"run_id,omitempty"`
	RunChecksum   string  `json:"run_sha256,omitempty"`
	SourceRunID   string  `json:"source_run_id,omitempty"`
	SourceDigest  string  `json:"source_sha256,omitempty"`
}

func (e ReviewEvidence) Invalid() bool {
	if e.State == "invalid" {
		return true
	}
	for _, check := range e.Checks {
		if check.Integrity == "invalid" {
			return true
		}
	}
	return false
}

// ReviewObservation is separate from reuse: it may inspect unsuccessful
// executions and checks that have not opted in, without execution authority.
// When validating a delivery, only its pinned references are consulted.
func ReviewObservation(version string, status gitrepo.Status, run string, saved *ReviewEvidence) ReviewEvidence {
	result := ReviewEvidence{State: "available", Checks: []ReviewCheck{}}
	fail := func(state, reason string) ReviewEvidence {
		result.State, result.Reason = state, reason
		return result
	}
	if saved != nil && len(saved.Checks) == 0 && saved.RunID == "" {
		return *saved
	}
	root := status.Root
	cfg, cfgErr := project.Load(root)
	if cfgErr != nil && saved == nil && run == "" {
		if errors.Is(cfgErr, project.ErrMissing) {
			return fail("missing", "No verification configuration is present.")
		}
		return fail("unknown", "Verification configuration is invalid or unreadable.")
	}
	var references []ReviewCheck
	if saved != nil {
		references = saved.Checks
	} else {
		for _, check := range cfg.Checks {
			references = append(references, ReviewCheck{ID: check.ID})
		}
	}
	if saved != nil && saved.RunID != "" {
		run = saved.RunID
	}
	hasReference := run != ""
	for _, ref := range references {
		hasReference = hasReference || ref.RunID != ""
	}
	if saved != nil && !hasReference {
		return *saved
	}
	storage, err := localstore.OpenAnslag(root, false)
	if errors.Is(err, fs.ErrNotExist) && !hasReference {
		return fail("missing", "No current verification evidence is available.")
	}
	if err != nil {
		return fail("invalid", "Could not open referenced verification storage safely.")
	}
	defer storage.Close()
	evidence, err := localstore.OpenDir(storage, "evidence", false)
	if err == nil {
		defer evidence.Close()
	}
	if saved == nil && run == "" {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fail("invalid", "Could not open verification evidence safely.")
		}
		// Read the current map only while it is stable. Pinned runs need no
		// lock: publication does not edit previously published run files.
		var lock *os.File
		if evidence != nil {
			lock, err = openRunLock(evidence, false)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fail("unknown", "Current evidence could not be inspected while verification is active or storage is unavailable.")
			}
		}
		if lock != nil {
			defer lock.Close()
		}
		current, err := readCurrent(storage)
		if err != nil {
			return fail("invalid", invalidCurrent(err).Reason)
		}
		if len(current.Checks) != 0 && lock == nil {
			return fail("invalid", "Current verification references have no matching evidence storage and lock.")
		}
		for i := range references {
			references[i].RunID = current.Checks[references[i].ID]
		}
	}
	if evidence == nil {
		if hasReference {
			return fail("invalid", "Referenced verification evidence storage is missing or unsafe.")
		}
		return fail("missing", "No current verification evidence is available.")
	}
	manifests := make(map[string]referencedManifest)
	get := func(id string) (manifest, decision) {
		m, ok := manifests[id]
		if !ok {
			m.data, m.failure = readManifest(evidence, id)
			manifests[id] = m
		}
		return m.data, m.failure
	}
	if run != "" {
		m, failure := get(run)
		if failure.Class == "INCOMPLETE" {
			result.RunID = run
			return fail("incomplete", failure.Reason)
		}
		if failure.Class != "" {
			return fail("invalid", failure.Reason)
		}
		if saved != nil && saved.RunID != "" {
			return fail("invalid", "The referenced unpublished verification run has changed.")
		}
		references = nil
		for _, record := range m.Results {
			references = append(references, ReviewCheck{ID: record.ID, RunID: run})
		}
	}
	state := baseState(root, &status)
	var observed bool
	if cfgErr == nil {
		state.Configuration = cfg.Checksum
	}
	probe := probeExecutables(root)
	for _, ref := range references {
		check := ReviewCheck{ID: ref.ID, RunID: ref.RunID, Applicability: "unknown", Integrity: "unavailable"}
		if ref.RunID == "" {
			check.Reason = "No current execution reference exists for this check."
			result.Checks = append(result.Checks, check)
			continue
		}
		m, failure := get(ref.RunID)
		switch {
		case failure.Class == "INCOMPLETE" && ref.RunChecksum == "":
			check.Reason = failure.Reason
		case failure.Class != "":
			check.Integrity, check.Reason = "invalid", failure.Reason
		case saved != nil && m.checksum != ref.RunChecksum:
			check.Integrity, check.Reason = "invalid", "Referenced verification manifest has changed."
		default:
			actualOnly := saved == nil && run == ""
			check = inspectReviewCheck(evidence, get, m, check, actualOnly)
			if saved != nil && (check.SourceRunID != ref.SourceRunID || check.SourceDigest != ref.SourceDigest ||
				check.Outcome != ref.Outcome || check.Execution != ref.Execution || check.Complete != ref.Complete) {
				check.Integrity, check.Reason = "invalid", "Referenced verification result or original execution has changed."
			}
			if check.Integrity == "valid" {
				switch {
				case cfgErr != nil || !sameContext(m, version, state):
					check.Applicability, check.Reason = "stale", "Verification is for a different configuration, revision or platform."
				case !matchesConfiguration(m, cfg):
					check.Integrity, check.Reason = "invalid", "Evidence contradicts the recorded verification configuration."
				default:
					if !observed {
						state, _ = snapshot(root, cfg, &status, false)
						observed = true
					}
					check.Applicability, check.Reason = reviewApplicability(m, state, cfg, check.ID, probe)
				}
			}
		}
		result.Checks = append(result.Checks, check)
	}
	return result
}

func inspectReviewCheck(dir *os.Root, get func(string) (manifest, decision), m manifest, check ReviewCheck, actualOnly bool) ReviewCheck {
	check.RunChecksum = m.checksum
	for _, record := range m.Results {
		if record.ID != check.ID || actualOnly && record.Execution != "executed" {
			continue
		}
		check.Outcome, check.Execution, check.Complete = record.Outcome, record.Execution, record.EvidenceComplete
		check.Integrity, check.SourceRunID = "valid", record.SourceRunID
		switch {
		case record.SourceRunID != "":
			source, failure := get(record.SourceRunID)
			check.SourceDigest = source.checksum
			if failure.Class == "" {
				original, found := source.actualResult(record.ID)
				if !found || !matchesOriginal(source, m.AnslagVersion, m.State, original, record) {
					failure = semanticEvidence(source.RunID, "original execution does not match the recorded reuse")
				} else {
					failure = verifyLogs(dir, source.RunID, *original.Logs)
				}
			}
			if record.SourceInvalid || failure.Class != "" {
				check.Integrity, check.Reason = "invalid", "Could not validate the recorded original execution. "+failure.Reason
			}
		case warned(record.Warnings, "LOG_INTEGRITY_INVALID"):
			check.Integrity, check.Reason = "invalid", "Verification recorded damaged command logs."
		case record.Logs != nil:
			if failure := verifyLogs(dir, m.RunID, *record.Logs); failure.Class != "" {
				check.Integrity, check.Reason = "invalid", failure.Reason
			}
		}
		return check
	}
	check.Integrity, check.Reason = "invalid", fmt.Sprintf("Run %s does not contain the referenced result for %q.", m.RunID, check.ID)
	return check
}

func reviewApplicability(m manifest, state projectState, cfg project.Config, id string, probe executableProbe) (string, string) {
	if m.State.WorkingTree != "" && m.State.WorkingTree != state.WorkingTree {
		return "stale", "Verification is for different working-tree contents."
	}
	if !m.Consistent || !state.known(cfg) {
		return "unknown", "Verification could not establish a stable, comparable project state."
	}
	if !m.State.same(state) {
		return "stale", "Verification is for different declared inputs."
	}
	for _, record := range m.Results {
		if record.ID == id {
			exe, resolveErr, identityErr := probe(record.Check.Command)
			switch {
			case resolveErr != nil || identityErr != nil || record.Executable.Checksum == "":
				return "unknown", "The verification executable could not be compared."
			case record.Executable != exe:
				return "stale", "Verification used a different executable."
			case warned(record.Warnings, "EXECUTABLE_CHANGED"):
				return "unknown", "The verification executable changed during execution."
			}
		}
	}
	return "applicable", ""
}

func (e ReviewEvidence) ValidStructure() bool {
	switch e.State {
	case "available", "missing", "unknown", "incomplete":
	default:
		return false
	}
	if e.Checks == nil || e.State != "available" && len(e.Checks) != 0 ||
		(e.State == "incomplete") != (e.RunID != "") || e.RunID != "" && !validRunID(e.RunID) {
		return false
	}
	seen := make(map[string]bool)
	for _, c := range e.Checks {
		if !project.ValidCheckID(c.ID) || seen[c.ID] || c.RunID != "" && !validRunID(c.RunID) ||
			c.RunChecksum != "" && (!digestPattern.MatchString(c.RunChecksum) || c.RunID == "") ||
			c.SourceRunID != "" && (!validRunID(c.SourceRunID) || !digestPattern.MatchString(c.SourceDigest) ||
				c.SourceRunID == c.RunID || c.Execution != "reused") ||
			c.SourceRunID == "" && (c.SourceDigest != "" || c.Execution == "reused") {
			return false
		}
		switch c.Applicability {
		case "applicable", "stale", "unknown":
		default:
			return false
		}
		switch c.Integrity {
		case "unavailable":
			if c.RunChecksum != "" || c.Outcome != "" || c.Execution != "" || c.Complete || c.Applicability != "unknown" {
				return false
			}
		case "valid":
			if c.RunChecksum == "" {
				return false
			}
			switch c.Outcome {
			case Pass, Fail, Error, Timeout, Cancelled, Skipped:
			default:
				return false
			}
			switch c.Execution {
			case "executed", "reused", "skipped":
			default:
				return false
			}
		default:
			return false
		}
		seen[c.ID] = true
	}
	return true
}
