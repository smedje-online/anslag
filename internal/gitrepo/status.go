package gitrepo

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type Status struct {
	Summary
	Root          string   `json:"root"`
	Changes       []Change `json:"changes"`
	Identity      string   `json:"-"`
	IdentityError error    `json:"-"`
}

type Summary struct {
	Name          string  `json:"name"`
	Branch        *string `json:"branch"`
	Head          *string `json:"head"`
	ShortHead     *string `json:"short_head"`
	Detached      bool    `json:"detached"`
	Clean         bool    `json:"clean"`
	Counts        Counts  `json:"counts"`
	Configuration bool    `json:"configuration_present"`
}

type Counts struct {
	Staged      int `json:"staged"`
	Unstaged    int `json:"unstaged"`
	Added       int `json:"added"`
	Modified    int `json:"modified"`
	Deleted     int `json:"deleted"`
	Untracked   int `json:"untracked"`
	Renamed     int `json:"renamed"`
	Copied      int `json:"copied"`
	TypeChanged int `json:"type_changed"`
	Conflicts   int `json:"conflicts"`
}

type Change struct {
	Path               string `json:"path"`
	PathBase64         string `json:"path_base64,omitempty"`
	OriginalPath       string `json:"original_path,omitempty"`
	OriginalPathBase64 string `json:"original_path_base64,omitempty"`
	Code               string `json:"code"`
	Index              string `json:"index"`
	Worktree           string `json:"worktree"`
}

func Inspect() (Status, error) {
	return inspect(nil, true)
}

// InspectIdentity additionally fingerprints the same captured porcelain and
// index state. An identity failure does not invalidate a reliable status.
func InspectIdentity() (Status, error) {
	return inspect(func(Status) bool { return true }, true)
}

// InspectTreeIdentity skips porcelain when only identity and refs are needed.
func InspectTreeIdentity() (Status, error) {
	return inspect(func(Status) bool { return true }, false)
}

// InspectWithIdentity runs ordinary status and, when needed, fingerprints
// the same protected Git snapshot. The callback sees repository metadata.
func InspectWithIdentity(needed func(Status) bool) (Status, error) {
	return inspect(needed, true)
}

func inspect(needed func(Status) bool, porcelain bool) (Status, error) {
	client, meta, status, err := discover()
	if err != nil {
		return Status{}, err
	}
	root := status.Root
	identity := needed != nil && needed(status)
	changes, err := scan(client, meta, &status, identity, porcelain)
	if err != nil {
		return Status{}, err
	}
	status.Changes = changes
	status.Clean = len(changes) == 0
	for _, change := range changes {
		status.Counts.add(change)
	}
	info, err := os.Lstat(filepath.Join(root, "anslag.yaml"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Status{}, &Problem{Inspection, "Could not check for anslag.yaml. Check access to the working tree."}
	default:
		status.Configuration = info.Mode().IsRegular() || info.Mode()&fs.ModeSymlink != 0
	}
	return status, nil
}

func discover() (git, metadata, Status, error) {
	client, err := openGit()
	if err != nil {
		return git{}, metadata{}, Status{}, err
	}
	// Native discovery and metadata reads must start in the same directory.
	// A configured external worktree may itself contain a different repository.
	client.dir, err = os.Getwd()
	if err != nil {
		return git{}, metadata{}, Status{}, &Problem{Inspection, "Could not locate the current directory. Run anslag status from the intended working tree."}
	}
	root, err := client.root()
	if err != nil {
		return git{}, metadata{}, Status{}, err
	}
	status := Status{Summary: Summary{Name: filepath.Base(root)}, Root: root}
	meta, err := readMetadata(client, &status)
	return client, meta, status, err
}

func (counts *Counts) add(change Change) {
	switch {
	case change.Code == "??":
		counts.Untracked++
	case change.Index == "unmerged":
		counts.Conflicts++
	default:
		if change.Index != "unchanged" {
			counts.Staged++
		}
		if change.Worktree != "unchanged" {
			counts.Unstaged++
		}
		counts.addType(change.Index)
		if change.Worktree != change.Index {
			counts.addType(change.Worktree)
		}
	}
}

func (counts *Counts) addType(classification string) {
	switch classification {
	case "added":
		counts.Added++
	case "modified":
		counts.Modified++
	case "deleted":
		counts.Deleted++
	case "renamed":
		counts.Renamed++
	case "copied":
		counts.Copied++
	case "type_changed":
		counts.TypeChanged++
	}
}

func parseChanges(output string) ([]Change, error) {
	changes := []Change{}
	invalid := &Problem{Inspection, "Git returned an unexpected status format. Check the Git version."}
	for output != "" {
		line, rest, terminated := strings.Cut(output, "\x00")
		output = rest
		if !terminated || len(line) < 3 || line[1] != ' ' {
			return nil, invalid
		}
		change := Change{}
		switch line[0] {
		case '?':
			change = Change{Path: line[2:], Code: "??", Index: "unchanged", Worktree: "untracked"}
		case '1', '2', 'u':
			fields := 9
			switch line[0] {
			case '2':
				fields = 10
			case 'u':
				fields = 11
			}
			parts := strings.SplitN(line, " ", fields)
			if len(parts) != fields || len(parts[1]) != 2 || parts[fields-1] == "" {
				return nil, invalid
			}
			change.Path, change.Code = parts[fields-1], parts[1]
			change.Index, change.Worktree = classify(change.Code[0]), classify(change.Code[1])
			if line[0] == 'u' {
				change.Index, change.Worktree = "unmerged", "unmerged"
			} else if change.Index == "" || change.Worktree == "" {
				return nil, invalid
			}
			if line[0] == '2' {
				change.OriginalPath, output, terminated = strings.Cut(output, "\x00")
				if !terminated || change.OriginalPath == "" {
					return nil, invalid
				}
			}
		default:
			return nil, invalid
		}
		change.PathBase64 = nonUTF8(change.Path)
		change.OriginalPathBase64 = nonUTF8(change.OriginalPath)
		changes = append(changes, change)
	}
	return changes, nil
}

func classify(code byte) string {
	switch code {
	case '.':
		return "unchanged"
	case 'M':
		return "modified"
	case 'T':
		return "type_changed"
	case 'A':
		return "added"
	case 'D':
		return "deleted"
	case 'R':
		return "renamed"
	case 'C':
		return "copied"
	default:
		return ""
	}
}

func nonUTF8(path string) string {
	if utf8.ValidString(path) {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(path))
}
