package verification

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"unicode/utf8"

	"github.com/smedje-online/anslag/internal/fingerprint"
	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/project"
)

type environmentIdentity struct {
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	Fingerprint string `json:"declared_values_hmac_sha256,omitempty"`
}

type projectState struct {
	Repository    string              `json:"repository"`
	Branch        *string             `json:"branch"`
	Revision      string              `json:"revision,omitempty"`
	WorkingTree   string              `json:"working_tree_sha256,omitempty"`
	TreeAlgorithm string              `json:"working_tree_algorithm,omitempty"`
	Configuration string              `json:"configuration_sha256,omitempty"`
	Environment   environmentIdentity `json:"environment"`
	Files         string              `json:"declared_files_sha256,omitempty"`
}

type executableIdentity struct {
	Path     string `json:"path,omitempty"`
	Target   string `json:"resolved_path,omitempty"`
	Checksum string `json:"sha256,omitempty"`
}

func baseState(root string, status *gitrepo.Status) projectState {
	state := projectState{Repository: root, TreeAlgorithm: gitrepo.TreeAlgorithm, Environment: environmentIdentity{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	if status != nil {
		state.Branch = status.Branch
		if status.Head != nil {
			state.Revision = *status.Head
		}
	}
	return state
}

func snapshot(root string, cfg project.Config, status *gitrepo.Status, provision bool) (projectState, []Warning) {
	state := baseState(root, nil)
	var warnings []Warning
	if status == nil {
		current, err := gitrepo.InspectTreeIdentity()
		if err != nil {
			warnings = append(warnings, Warning{"WORKING_TREE_UNAVAILABLE", err.Error()})
		} else {
			status = &current
		}
	}
	if status != nil {
		observedRoot, err := project.CanonicalRoot(status.Root)
		if err != nil || root != observedRoot {
			warnings = append(warnings, Warning{"WORKING_TREE_UNAVAILABLE", "The inspected repository could not be matched to the execution root."})
		} else {
			state = baseState(root, status)
			state.WorkingTree = status.Identity
			if status.IdentityError != nil {
				warnings = append(warnings, Warning{"WORKING_TREE_UNAVAILABLE", status.IdentityError.Error()})
			}
		}
	}
	var err error
	state.Files, err = project.FileInputs(root, cfg.Inputs.Files)
	if err != nil {
		warnings = append(warnings, Warning{"DECLARED_FILE_UNAVAILABLE", "A declared input could not be identified as a readable, contained file."})
	}
	state.Environment.Fingerprint, err = project.EnvironmentFingerprint(root, cfg.Inputs.Environment, provision)
	if err != nil {
		warnings = append(warnings, Warning{"ENVIRONMENT_IDENTITY_UNAVAILABLE", "The declared environment values could not be fingerprinted with a private local key."})
	}
	observed, err := project.Load(root)
	if err == nil {
		state.Configuration = observed.Checksum
	}
	return state, warnings
}

type executableProbe func(command string) (executableIdentity, error, error)

// Deduplicate repeated commands within one observation phase only.
// Actual launches always resolve and identify the executable again.
func probeExecutables(root string) executableProbe {
	type observation struct {
		id                      executableIdentity
		resolveErr, identityErr error
	}
	observed := make(map[string]observation)
	return func(command string) (executableIdentity, error, error) {
		if previous, ok := observed[command]; ok {
			return previous.id, previous.resolveErr, previous.identityErr
		}
		id, resolveErr, identityErr := identifyExecutable(root, command)
		observed[command] = observation{id, resolveErr, identityErr}
		return id, resolveErr, identityErr
	}
}

func (s projectState) known(cfg project.Config) bool {
	return utf8.ValidString(s.Repository) && s.Revision != "" && s.WorkingTree != "" &&
		s.Configuration != "" && s.Files != "" &&
		(len(cfg.Inputs.Environment) == 0 || s.Environment.Fingerprint != "")
}

func (s projectState) same(other projectState) bool {
	s.Branch, other.Branch = nil, nil
	return s == other
}

func identifyExecutable(root, command string) (executableIdentity, error, error) {
	path, err := resolveExecutable(root, command)
	if err != nil {
		return executableIdentity{}, err, nil
	}
	id := executableIdentity{Path: path}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return id, nil, err
	}
	id.Target = target
	if !utf8.ValidString(path) || !utf8.ValidString(target) {
		return id, nil, errors.New("executable path is not representable as UTF-8")
	}
	dir, err := os.OpenRoot(filepath.Dir(target))
	if err != nil {
		return id, nil, err
	}
	defer dir.Close()
	name := filepath.Base(target)
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return id, nil, errors.New("executable is not a readable regular file")
	}
	id.Checksum, _, err = fingerprint.Regular(dir, name, info)
	return id, nil, err
}
