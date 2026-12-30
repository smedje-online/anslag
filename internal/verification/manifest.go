package verification

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/smedje-online/anslag/internal/fingerprint"
	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/project"
)

const evidenceSchema = 1
const manifestLimit = 32 << 20

var runIDPattern = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}Z-[a-z2-7]{26,128}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var revisionPattern = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)

func validRunID(id string) bool {
	if !runIDPattern.MatchString(id) {
		return false
	}
	_, err := time.Parse(runStamp, id[:len(runStamp)])
	return err == nil
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type artifact struct {
	Name     string `json:"name"`
	Size     int64  `json:"size_bytes"`
	Checksum string `json:"sha256"`
}

type logArtifacts struct {
	Stdout artifact `json:"stdout"`
	Stderr artifact `json:"stderr"`
}

type executionRecord struct {
	Result
	Check                project.Check      `json:"check"`
	Executable           executableIdentity `json:"executable"`
	StartedAt            *time.Time         `json:"started_at,omitempty"`
	CompletedAt          *time.Time         `json:"completed_at,omitempty"`
	Process              string             `json:"process_status,omitempty"`
	Logs                 *logArtifacts      `json:"logs,omitempty"`
	ExecutableConsistent bool               `json:"executable_consistent"`
	ReuseEligible        bool               `json:"reuse_eligible"`
	SourceInvalid        bool               `json:"source_invalid,omitempty"`
}

type manifest struct {
	SchemaVersion   int               `json:"schema_version"`
	ReferenceSchema int               `json:"reference_schema_version,omitempty"`
	RunID           string            `json:"run_id"`
	AnslagVersion   string            `json:"anslag_version"`
	StartedAt       time.Time         `json:"started_at"`
	CompletedAt     time.Time         `json:"completed_at"`
	DurationMS      int64             `json:"duration_ms"`
	Selected        []string          `json:"selected"`
	State           projectState      `json:"state"`
	FinalState      projectState      `json:"final_state"`
	Consistent      bool              `json:"project_state_consistent"`
	Results         []executionRecord `json:"results"`
	Warnings        []Warning         `json:"warnings,omitempty"`
}

func publish(dir *os.Root, data manifest) error {
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	if len(body) > manifestLimit {
		return errors.New("evidence manifest exceeds the size limit")
	}
	checksum := fmt.Appendf(nil, "%x\n", sha256.Sum256(body))
	// Both files are complete before publication. Publishing the checksum
	// last commits the pair; a reader never accepts an absent checksum.
	for _, file := range []struct {
		name string
		body []byte
	}{
		{"manifest.json", body},
		{"manifest.sha256", checksum},
	} {
		if err := writeSyncedFile(dir, file.name+".pending", file.body); err != nil {
			return err
		}
	}
	if err := dir.Rename("manifest.json.pending", "manifest.json"); err != nil {
		return err
	}
	if err := dir.Rename("manifest.sha256.pending", "manifest.sha256"); err != nil {
		return err
	}
	return syncRunDirectory(dir)
}

func writeSyncedFile(dir *os.Root, name string, body []byte) error {
	file, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(body)
	return errors.Join(writeErr, file.Sync(), file.Close())
}

func readArtifact(dir *os.Root, name string, limit int64) ([]byte, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("expected a bounded regular evidence file")
	}
	file, err := fingerprint.OpenRegular(dir, name, info)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	if err := errors.Join(readErr, file.Close()); err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, errors.New("evidence file changed while reading it")
	}
	return data, nil
}

func readManifest(dir *os.Root, id string) (manifest, decision) {
	if !validRunID(id) {
		return manifest{}, semanticEvidence(id, "invalid referenced run ID")
	}
	run, err := openDirectory(dir, id)
	if err != nil {
		return manifest{}, invalidEvidence(id, err)
	}
	defer run.Close()
	checksum, err := readArtifact(run, "manifest.sha256", 65)
	if errors.Is(err, fs.ErrNotExist) {
		return manifest{}, incompletePublication(id)
	}
	if err != nil {
		return manifest{}, invalidEvidence(id, err)
	}
	body, err := readArtifact(run, "manifest.json", manifestLimit)
	if err != nil {
		return manifest{}, invalidEvidence(id, err)
	}
	if string(checksum) != fmt.Sprintf("%x\n", sha256.Sum256(body)) {
		return manifest{}, invalidEvidence(id, errors.New("manifest checksum mismatch"))
	}
	var data manifest
	if err := json.Unmarshal(body, &data); err != nil {
		return manifest{}, invalidEvidence(id, errors.New("malformed manifest"))
	}
	// The manifest is Anslag-owned. Reject duplicate fields, alternate
	// encodings and unknown fields instead of trusting an ambiguous record.
	canonical, err := json.Marshal(data)
	var compact bytes.Buffer
	if err != nil || json.Compact(&compact, body) != nil || !bytes.Equal(canonical, compact.Bytes()) {
		return manifest{}, invalidEvidence(id, errors.New("ambiguous manifest encoding"))
	}
	if !data.validStructure(id) {
		return manifest{}, semanticEvidence(id, "manifest has contradictory or unsupported structure")
	}
	if data.ReferenceSchema == 0 {
		return manifest{}, decision{Class: "STALE", Reason: "Referenced evidence predates current execution references."}
	}
	if data.ReferenceSchema != currentSchema || data.State.TreeAlgorithm != gitrepo.TreeAlgorithm || !data.valid() {
		return manifest{}, semanticEvidence(id, "manifest has contradictory or unsupported metadata")
	}
	return data, decision{}
}

func (m manifest) validStructure(id string) bool {
	if m.SchemaVersion != evidenceSchema || !validRunID(id) || m.RunID != id || m.AnslagVersion == "" ||
		m.StartedAt.IsZero() || m.CompletedAt.Before(m.StartedAt) || m.DurationMS < 0 ||
		len(m.Selected) == 0 || len(m.Selected) != len(m.Results) {
		return false
	}
	seen := make(map[string]bool)
	for i, record := range m.Results {
		if !project.ValidCheckID(record.ID) || record.ID != m.Selected[i] || record.ID != record.Check.ID || seen[record.ID] ||
			record.Check.Command == "" || record.Check.Args == nil || record.Check.Timeout <= 0 ||
			record.DurationMS < 0 {
			return false
		}
		seen[record.ID] = true
	}
	return true
}

func (m manifest) valid() bool {
	if m.StartedAt.UTC().Format(runStamp) != m.RunID[:len(runStamp)] ||
		m.FinalState.TreeAlgorithm != m.State.TreeAlgorithm || m.State.Configuration == "" ||
		!m.State.valid() || !m.FinalState.valid() ||
		m.Consistent && (!m.State.same(m.FinalState) || m.State.Revision == "" ||
			m.State.WorkingTree == "" || m.State.Files == "") ||
		warned(m.Warnings, "WORKING_TREE_CHANGED") && (m.Consistent || m.State.WorkingTree == "" ||
			m.FinalState.WorkingTree == "" || m.State.WorkingTree == m.FinalState.WorkingTree) {
		return false
	}
	for _, record := range m.Results {
		if !record.validReferences(m) || !record.validLaunchPath(m.State) ||
			warned(record.Warnings, "EXECUTABLE_CHANGED") && (record.ExecutableConsistent || record.ReuseEligible) ||
			warned(record.Warnings, "WORKING_TREE_CHANGED") && (m.Consistent || record.ReuseEligible) {
			return false
		}
		switch record.Execution {
		case "executed":
			if record.SourceRunID != "" || record.SourceInvalid || record.Outcome == Skipped ||
				record.StartedAt == nil || record.StartedAt.Before(m.StartedAt) ||
				record.CompletedAt != nil && (record.CompletedAt.Before(*record.StartedAt) || record.CompletedAt.After(m.CompletedAt)) ||
				!record.validProcess() {
				return false
			}
		case "reused":
			if record.Outcome != Pass && record.Outcome != Error || record.Process != "" ||
				record.StartedAt != nil || record.CompletedAt != nil || !record.Check.Reuse ||
				record.ExitCode == nil || *record.ExitCode != 0 || record.Logs == nil ||
				!digestPattern.MatchString(record.Executable.Checksum) ||
				record.SourceInvalid != (sourceWarning(record.Warnings) != nil) ||
				record.SourceInvalid && (record.Outcome != Error || record.EvidenceComplete) ||
				record.Outcome == Pass && !record.ReuseEligible {
				return false
			}
		case "skipped":
			if record.Outcome != Skipped || record.SourceRunID != "" || record.SourceInvalid ||
				record.EvidenceComplete || record.ExitCode != nil || record.Process != "" {
				return false
			}
		default:
			return false
		}
		if record.ReuseEligible && (!m.Consistent || !record.ExecutableConsistent || !record.Check.Reuse || !record.EvidenceComplete ||
			record.Outcome != Pass || record.Execution == "skipped") {
			return false
		}
		if record.EvidenceComplete && (record.Logs == nil || !digestPattern.MatchString(record.Executable.Checksum) ||
			record.Executable.Path == "" || record.Executable.Target == "" || incompleteWarning(record.Warnings) ||
			record.Execution == "executed" && (record.Process == "" ||
				record.StartedAt == nil || record.StartedAt.IsZero() ||
				record.CompletedAt == nil || record.CompletedAt.Before(*record.StartedAt))) {
			return false
		}
		if record.Outcome == Pass && (record.ExitCode == nil || *record.ExitCode != 0) {
			return false
		}
		switch record.Outcome {
		case Pass, Fail, Error, Timeout, Cancelled, Skipped:
		default:
			return false
		}
	}
	return true
}

func warned(warnings []Warning, code string) bool {
	for _, warning := range warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}

func (r executionRecord) validLaunchPath(state projectState) bool {
	launch := r.Executable.Path
	if r.ExecutableConsistent && (launch == "" || r.Executable.Target == "" ||
		!digestPattern.MatchString(r.Executable.Checksum)) {
		return false
	}
	// Missing executables can be recorded for unsuccessful checks. Use
	// native path rules only for history from this operating system.
	if launch == "" || state.Environment.OS != runtime.GOOS {
		return true
	}
	expected, explicit, err := executablePath(state.Repository, r.Check.Command)
	if err != nil || !filepath.IsAbs(launch) {
		return false
	}
	if !explicit || launch == expected {
		return true
	}
	// Windows LookPath can append an extension supplied by the historical
	// PATHEXT. Do not query today's PATHEXT to validate an old launch path.
	suffix, ok := strings.CutPrefix(launch, expected)
	return runtime.GOOS == "windows" && ok && len(suffix) > 1 && suffix[0] == '.' &&
		!strings.ContainsAny(suffix, `:\/`)
}

func (s projectState) valid() bool {
	if s.Repository == "" || s.Environment.OS == "" || s.Environment.Arch == "" ||
		s.Revision != "" && !revisionPattern.MatchString(s.Revision) {
		return false
	}
	for _, sum := range []string{s.WorkingTree, s.Configuration, s.Files, s.Environment.Fingerprint} {
		if sum != "" && !digestPattern.MatchString(sum) {
			return false
		}
	}
	return true
}

func incompleteWarning(warnings []Warning) bool {
	for _, warning := range warnings {
		switch warning.Code {
		case "OUTPUT_DRAIN_INCOMPLETE", "LOG_STORAGE_FAILED", "LOG_INTEGRITY_INVALID", "EXECUTION_METADATA_INCOMPLETE":
			return true
		}
	}
	return false
}

func sourceWarning(warnings []Warning) *Warning {
	for _, warning := range warnings {
		switch warning.Code {
		case "EVIDENCE_SOURCE_MISSING", "EVIDENCE_INTEGRITY_INVALID", "EVIDENCE_SEMANTIC_INVALID",
			"EVIDENCE_PUBLICATION_INCOMPLETE":
			return &warning
		}
	}
	return nil
}

func (r executionRecord) validProcess() bool {
	if r.ExitCode != nil {
		if *r.ExitCode < 0 || r.Process != "exit status "+strconv.Itoa(*r.ExitCode) {
			return false
		}
		return r.Outcome != Fail || *r.ExitCode != 0
	}
	if r.Outcome == Pass || r.Outcome == Fail {
		return false
	}
	return r.Process == "" || strings.HasPrefix(r.Process, "signal: ")
}

func (r executionRecord) validReferences(m manifest) bool {
	if r.Execution == "reused" && (!validRunID(r.SourceRunID) || r.SourceRunID == m.RunID) {
		return false
	}
	// Require the two deterministic basenames; never interpret manifest paths.
	for _, ref := range []struct {
		given  string
		stream string
	}{
		{r.StdoutLog, "stdout"}, {r.StderrLog, "stderr"},
	} {
		if ref.given != "" && ref.given != logName(r.ID, ref.stream) {
			return false
		}
	}
	if r.Logs == nil {
		return true
	}
	return r.Logs.Stdout.valid(r.StdoutLog) && r.Logs.Stderr.valid(r.StderrLog)
}

func (a artifact) valid(name string) bool {
	return name != "" && a.Name == name && a.Size >= 0 && digestPattern.MatchString(a.Checksum)
}

func verifyLogs(dir *os.Root, id string, logs logArtifacts) decision {
	run, err := openDirectory(dir, id)
	if err != nil {
		return invalidEvidence(id, err)
	}
	defer run.Close()
	if err := validateLogs(run, logs); err != nil {
		return invalidEvidence(id, err)
	}
	return decision{}
}

func validateLogs(run *os.Root, logs logArtifacts) error {
	for _, log := range []artifact{logs.Stdout, logs.Stderr} {
		info, err := logInfo(run, log)
		if err != nil {
			return err
		}
		digest, _, err := fingerprint.Regular(run, log.Name, info)
		if err != nil {
			return err
		}
		if digest != log.Checksum {
			return errors.New("log checksum mismatch")
		}
	}
	return nil
}

func logInfo(dir *os.Root, log artifact) (fs.FileInfo, error) {
	info, err := dir.Lstat(log.Name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() != log.Size {
		return nil, errors.New("log type or size mismatch")
	}
	return info, nil
}

func incompletePublication(id string) decision {
	return decision{Class: "INCOMPLETE", Reason: "Run " + id + " has no publication checksum.",
		Warning: &Warning{"EVIDENCE_PUBLICATION_INCOMPLETE", "Evidence from run " + id + " was not fully published."}}
}

func invalidEvidence(id string, err error) decision {
	if errors.Is(err, fs.ErrNotExist) {
		return decision{Class: "INVALID", Reason: "Required evidence is missing from run " + id + ".",
			Warning: &Warning{"EVIDENCE_SOURCE_MISSING", "Required evidence is missing from run " + id + "."}}
	}
	message := "Could not validate evidence from run " + id + ": " + strings.TrimSuffix(err.Error(), ".") + "."
	return decision{Class: "INVALID", Reason: message, Warning: &Warning{"EVIDENCE_INTEGRITY_INVALID", message}}
}

func semanticEvidence(id, reason string) decision {
	message := "Could not reconcile evidence from run " + id + ": " + reason + "."
	return decision{Class: "INVALID", Reason: message, Warning: &Warning{"EVIDENCE_SEMANTIC_INVALID", message}}
}
