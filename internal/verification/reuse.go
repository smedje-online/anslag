package verification

import (
	"errors"
	"io/fs"
	"os"
	"slices"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/project"
)

type EvidenceSummary struct {
	Selected int        `json:"selected"`
	Reusable int        `json:"reusable"`
	Checks   []decision `json:"checks,omitempty"`
}

type decision struct {
	ID          string   `json:"id"`
	Class       string   `json:"classification"`
	Reason      string   `json:"reason"`
	SourceRunID string   `json:"source_run_id,omitempty"`
	Warning     *Warning `json:"warning,omitempty"`
	source      executionRecord
}

// referenceLookup reads only the manifests named by current.json, once per
// run ID in this operation. Historical directories are never enumerated.
type referenceLookup struct {
	evidence  *os.Root
	current   currentFile
	failure   decision
	manifests map[string]referencedManifest
}

type referencedManifest struct {
	data    manifest
	failure decision
}

func (l *referenceLookup) candidate(id string) (manifest, executionRecord, decision) {
	if l.failure.Class != "" {
		return manifest{}, executionRecord{}, l.failure
	}
	run := l.current.Checks[id]
	if run == "" {
		return manifest{}, executionRecord{}, decision{Class: "MISSING", Reason: "No current execution reference exists for this check."}
	}
	if l.manifests == nil {
		l.manifests = make(map[string]referencedManifest)
	}
	entry, found := l.manifests[run]
	if !found {
		entry.data, entry.failure = readManifest(l.evidence, run)
		l.manifests[run] = entry
	}
	if entry.failure.Class != "" {
		return manifest{}, executionRecord{}, entry.failure
	}
	record, found := entry.data.actualResult(id)
	if !found {
		return manifest{}, executionRecord{}, semanticEvidence(run, "reference does not name an actual execution of this check")
	}
	return entry.data, record, decision{}
}

func (l *referenceLookup) lookup(version string, state projectState, cfg project.Config, check project.Check, executable executableIdentity) decision {
	m, record, failure := l.candidate(check.ID)
	if failure.Class != "" {
		return failure
	}
	if !sameContext(m, version, state) {
		return decision{Class: "STALE", Reason: "The current execution is for a different verification state."}
	}
	if !matchesConfiguration(m, cfg) {
		return semanticEvidence(m.RunID, "check definitions contradict the recorded configuration identity")
	}
	if m.Consistent && !m.State.same(state) || record.ExecutableConsistent && record.Executable != executable {
		return decision{Class: "STALE", Reason: "The current execution used a different verification state or executable."}
	}
	switch {
	case record.Outcome != Pass:
		return decision{Class: "FAILED", Reason: "The current actual execution reported " + string(record.Outcome) + "."}
	case !record.ReuseEligible || !m.State.same(state) || record.Executable != executable:
		return decision{Class: "INCOMPLETE", Reason: "The current execution lacks complete evidence or a reliable, stable state.",
			Warning: &Warning{"EVIDENCE_INCOMPLETE", "Current execution evidence is incomplete or could not establish a stable state."}}
	}
	if failure := verifyLogs(l.evidence, m.RunID, *record.Logs); failure.Class != "" {
		return failure
	}
	return decision{Class: "REUSABLE", Reason: "Original execution: " + m.RunID + ".", SourceRunID: m.RunID, source: record}
}

func (m manifest) actualResult(id string) (executionRecord, bool) {
	i := slices.Index(m.Selected, id)
	if i < 0 || m.Results[i].Execution != "executed" {
		return executionRecord{}, false
	}
	return m.Results[i], true
}

func matchesConfiguration(m manifest, cfg project.Config) bool {
	for _, record := range m.Results {
		if !slices.ContainsFunc(cfg.Checks, func(check project.Check) bool { return sameCheck(check, record.Check) }) {
			return false
		}
	}
	return true
}

func sameContext(m manifest, version string, state projectState) bool {
	prior := m.State
	return m.AnslagVersion == version && prior.Repository == state.Repository &&
		prior.Configuration == state.Configuration && prior.TreeAlgorithm == state.TreeAlgorithm &&
		prior.Revision == state.Revision && prior.Environment.OS == state.Environment.OS &&
		prior.Environment.Arch == state.Environment.Arch
}

func revalidateSource(dir *os.Root, version string, state projectState, record executionRecord) decision {
	source, failure := readManifest(dir, record.SourceRunID)
	if failure.Warning != nil {
		return failure
	}
	original, found := source.actualResult(record.ID)
	if !found || !matchesOriginal(source, version, state, original, record) {
		return semanticEvidence(record.SourceRunID, "the original execution metadata changed during verification")
	}
	return verifyLogs(dir, record.SourceRunID, *record.Logs)
}

func matchesOriginal(source manifest, version string, state projectState, original, reused executionRecord) bool {
	return source.AnslagVersion == version && source.State.same(state) && original.ReuseEligible &&
		sameCheck(reused.Check, original.Check) && original.Executable == reused.Executable &&
		original.Logs != nil && reused.Logs != nil && *original.Logs == *reused.Logs &&
		reused.DurationMS == original.DurationMS
}

func sameCheck(a, b project.Check) bool {
	return a.ID == b.ID && a.Command == b.Command && slices.Equal(a.Args, b.Args) &&
		a.Timeout == b.Timeout && a.Reuse == b.Reuse
}

func decide(lookup *referenceLookup, version string, cfg project.Config, state projectState, warnings []Warning, check project.Check, authorised, force bool, probe executableProbe) (decision, executableIdentity) {
	switch {
	case !check.Reuse:
		if force {
			return decision{Class: "FORCED", Reason: "Anslag reuse was bypassed with --force."}, executableIdentity{}
		}
		return decision{Class: "DISABLED", Reason: "This check has not opted into reuse."}, executableIdentity{}
	case !authorised:
		return decision{Class: "UNKNOWN", Reason: "Execution authorisation is not currently valid."}, executableIdentity{}
	}
	executable, resolveErr, identityErr := probe(check.Command)
	switch {
	case force:
		return decision{Class: "FORCED", Reason: "Anslag reuse was bypassed with --force."}, executable
	case lookup.failure.Class != "":
		return lookup.failure, executable
	case !state.known(cfg):
		reason := "The project state could not be established reliably."
		if len(warnings) != 0 {
			reason = warnings[0].Message
		}
		return decision{Class: "UNKNOWN", Reason: reason}, executable
	case resolveErr != nil || identityErr != nil:
		return decision{Class: "UNKNOWN", Reason: "The selected executable could not be reliably identified."}, executable
	}
	return lookup.lookup(version, state, cfg, check, executable), executable
}

type EvidenceInspection struct {
	version, root string
	cfg           project.Config
	authorised    bool
	lookup        referenceLookup
	lock          *os.File
}

// PrepareEvidence is read-only. Where present, take the shared writer lock
// for the status observation; never create a lock or storage from status.
func PrepareEvidence(version, root string, cfg project.Config, authorised bool) *EvidenceInspection {
	e := &EvidenceInspection{version: version, root: root, cfg: cfg, authorised: authorised}
	if !authorised || !hasReuse(cfg.Checks) {
		return e
	}
	dir, err := localstore.OpenAnslag(root, false)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			e.lookup.failure = unavailableReferences()
		}
		return e
	}
	defer dir.Close()
	e.lookup.evidence, err = localstore.OpenDir(dir, "evidence", false)
	if err == nil {
		e.lock, err = openRunLock(e.lookup.evidence, false)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		e.lookup.failure = unavailableReferences()
		return e
	}
	e.lookup.current, err = readCurrent(dir)
	if err != nil {
		e.lookup.failure = invalidCurrent(err)
	} else if len(e.lookup.current.Checks) != 0 && e.lock == nil {
		e.lookup.failure = unavailableReferences()
	}
	return e
}

func (e *EvidenceInspection) Close() {
	if e.lock != nil {
		e.lock.Close()
	}
	if e.lookup.evidence != nil {
		e.lookup.evidence.Close()
	}
}

func hasReuse(checks []project.Check) bool {
	return slices.ContainsFunc(checks, func(check project.Check) bool { return check.Reuse })
}

func (e *EvidenceInspection) NeedsIdentity(status gitrepo.Status) bool {
	state := baseState(e.root, &status)
	state.Configuration = e.cfg.Checksum
	for _, check := range e.cfg.Checks {
		if check.Reuse {
			m, _, failure := e.lookup.candidate(check.ID)
			if failure.Class == "" && sameContext(m, e.version, state) {
				return true
			}
		}
	}
	return false
}

func (e *EvidenceInspection) Summary(status gitrepo.Status, withIdentity, verbose bool) EvidenceSummary {
	summary := EvidenceSummary{Selected: len(e.cfg.Checks)}
	state := baseState(e.root, &status)
	state.Configuration = e.cfg.Checksum
	var warnings []Warning
	if withIdentity {
		state, warnings = snapshot(e.root, e.cfg, &status, false)
		if state.Configuration != e.cfg.Checksum {
			state.Configuration = ""
		}
	}
	probe := probeExecutables(e.root)
	for _, check := range e.cfg.Checks {
		var selected decision
		if check.Reuse && e.authorised && !withIdentity {
			selected = e.lookup.lookup(e.version, state, e.cfg, check, executableIdentity{})
		} else {
			selected, _ = decide(&e.lookup, e.version, e.cfg, state, warnings, check, e.authorised, false, probe)
		}
		if selected.Class == "REUSABLE" {
			summary.Reusable++
		}
		if verbose {
			selected.ID = check.ID
			summary.Checks = append(summary.Checks, selected)
		}
	}
	return summary
}

func unavailableReferences() decision {
	return decision{Class: "UNKNOWN", Reason: "Current evidence references could not be inspected safely."}
}
