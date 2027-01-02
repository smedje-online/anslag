package review

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/smedje-online/anslag/internal/fingerprint"
	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/localstore"
	"github.com/smedje-online/anslag/internal/verification"
)

const (
	legacySchema  = 1
	schema        = 2
	metadataLimit = 32 << 20
	completeDiff  = "complete.diff"
	incrementDiff = "incremental.diff"
	changesFile   = "changes.json"
	summaryFile   = "summary.md"
)

var (
	reviewID = regexp.MustCompile(`^review-(?:[a-z0-9][a-z0-9_-]{0,63}--)?[a-z2-7]{26}$`)
	seriesID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	digest   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func ValidSeries(id string) bool {
	return seriesID.MatchString(id) && !strings.HasPrefix(strings.ToLower(id), "review-")
}

func ValidReference(id string) bool {
	return reviewID.MatchString(id) || ValidSeries(id)
}

// Named exact IDs encode the series separately from the random delivery suffix.
func idSeries(id string) string {
	suffix := len(id) - 26
	if suffix == len("review-") {
		return ""
	}
	return id[len("review-") : suffix-2]
}

type Reference struct {
	ID       string `json:"review_id"`
	Checksum string `json:"manifest_sha256"`
}

func (r Reference) valid() bool {
	return reviewID.MatchString(r.ID) && digest.MatchString(r.Checksum)
}

type FileRef struct {
	Path     string `json:"path"`
	Checksum string `json:"sha256"`
	Size     int64  `json:"size_bytes"`
}

type Summary struct {
	ID           string                      `json:"review_id"`
	Series       string                      `json:"series,omitempty"`
	Revision     *int                        `json:"revision,omitempty"`
	CreatedAt    time.Time                   `json:"created_at"`
	Repository   string                      `json:"repository"`
	Baseline     string                      `json:"baseline"`
	Head         string                      `json:"candidate_revision"`
	WorkingTree  string                      `json:"working_tree_sha256"`
	Complete     gitrepo.DiffStats           `json:"changes"`
	Incremental  *gitrepo.DiffStats          `json:"incremental,omitempty"`
	Verification verification.ReviewEvidence `json:"verification"`
}

type Manifest struct {
	Schema int `json:"schema_version"`
	Summary
	Root          string     `json:"repository_root"`
	BaselineRef   string     `json:"baseline_ref"`
	TreeAlgorithm string     `json:"working_tree_algorithm"`
	CandidateTree string     `json:"candidate_git_tree"`
	Previous      *Reference `json:"previous,omitempty"`
	Assignments   []FileRef  `json:"assignments"`
	Artifacts     []FileRef  `json:"artifacts"`
}

type Changes struct {
	Complete    []gitrepo.DiffFile  `json:"complete"`
	Incremental *[]gitrepo.DiffFile `json:"incremental,omitempty"`
}

type Delivery struct {
	Manifest
	Changes     Changes
	Historical  string
	Observation *verification.ReviewEvidence
	pending     bool
}

func (s Summary) Directory() string { return "review/anslag/reviews/" + s.ID + "/" }

func (d Delivery) Directory() string {
	if d.pending {
		return "review/anslag/reviews/" + pendingPrefix + d.ID + "/"
	}
	return d.Summary.Directory()
}

func (m Manifest) valid(id string) bool {
	if (m.Schema != legacySchema && m.Schema != schema) || !reviewID.MatchString(id) || m.ID != id || m.CreatedAt.IsZero() ||
		!filepath.IsAbs(m.Root) || !utf8.ValidString(m.Root) || m.Repository != filepath.Base(m.Root) ||
		!validRefText(m.BaselineRef) || !gitrepo.ValidObjectID(m.Baseline) || !gitrepo.ValidObjectID(m.Head) ||
		!gitrepo.ValidObjectID(m.CandidateTree) || len(m.Baseline) != len(m.Head) || len(m.Baseline) != len(m.CandidateTree) ||
		!digest.MatchString(m.WorkingTree) || m.TreeAlgorithm != gitrepo.TreeAlgorithm ||
		!m.Verification.ValidStructure() || !validStats(m.Complete) || m.Assignments == nil {
		return false
	}
	if m.Series == "" {
		if m.Revision != nil {
			return false
		}
	} else if !ValidSeries(m.Series) || m.Revision == nil || *m.Revision < 0 {
		return false
	}
	if idSeries(m.ID) != strings.ToLower(m.Series) {
		return false
	}
	incremental := m.Revision != nil && *m.Revision > 0
	if incremental != (m.Previous != nil) || incremental != (m.Incremental != nil) ||
		incremental && (!m.Previous.valid() || m.Previous.ID == id || !validStats(*m.Incremental)) {
		return false
	}
	names := []string{summaryFile, changesFile, completeDiff}
	if incremental {
		names = append(names, incrementDiff)
	}
	if len(m.Artifacts) != len(names) {
		return false
	}
	for i, file := range m.Artifacts {
		if file.Path != names[i] || !file.valid() {
			return false
		}
	}
	paths := make(map[string]bool)
	for _, file := range m.Assignments {
		if !validAssignment(file.Path) || !file.valid() || paths[file.Path] {
			return false
		}
		paths[file.Path] = true
	}
	return true
}

func validRefText(ref string) bool {
	return ref != "" && utf8.ValidString(ref) && !strings.ContainsAny(ref, "\x00\r\n")
}

func validStats(s gitrepo.DiffStats) bool {
	return s.Files >= 0 && s.Added >= 0 && s.Deleted >= 0 && s.Binary >= 0 && s.Binary <= s.Files
}

func (f FileRef) valid() bool { return f.Size >= 0 && digest.MatchString(f.Checksum) }

func validAssignment(path string) bool {
	if !fsPath(path) || strings.HasPrefix(strings.ToLower(path)+"/", "review/anslag/") {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if strings.EqualFold(part, ".git") || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func fsPath(path string) bool {
	if path == "." || strings.ContainsAny(path, "\\:\x00") || !utf8.ValidString(path) {
		return false
	}
	_, err := filepath.Localize(path)
	return err == nil
}

func describeFile(dir *os.Root, name string) (FileRef, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return FileRef{}, err
	}
	if !info.Mode().IsRegular() {
		return FileRef{}, errors.New("expected a regular file, not a link or directory")
	}
	sum, size, err := fingerprint.Regular(dir, name, info)
	return FileRef{name, sum, size}, err
}

func describeAssignments(root string, paths []string) ([]FileRef, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	files := make([]FileRef, 0, len(paths))
	seen := make(map[string]bool)
	for _, path := range paths {
		if !validAssignment(path) || seen[path] {
			return nil, fmt.Errorf("invalid or duplicate repository-relative assignment path %q", path)
		}
		seen[path] = true
		file, err := assignmentFile(dir, path)
		if err != nil {
			return nil, fmt.Errorf("assignment %q: %w", path, err)
		}
		files = append(files, file)
	}
	return files, nil
}

func assignmentFile(dir *os.Root, path string) (FileRef, error) {
	parts := strings.Split(path, "/")
	for _, component := range parts[:len(parts)-1] {
		next, err := localstore.OpenDir(dir, component, false)
		if err != nil {
			return FileRef{}, err
		}
		defer next.Close()
		dir = next
	}
	file, err := describeFile(dir, parts[len(parts)-1])
	file.Path = path
	return file, err
}

func jsonBody(data any) ([]byte, error) {
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil || len(body)+1 > metadataLimit {
		return nil, errors.New("review metadata exceeds the storage limit or could not be encoded")
	}
	return append(body, '\n'), nil
}

func readManifest(dir *os.Root, id string) (Manifest, Reference, error) {
	body, err := localstore.Read(dir, "manifest.json", metadataLimit)
	if err != nil {
		return Manifest{}, Reference{}, err
	}
	marker, err := localstore.Read(dir, "manifest.sha256", 65)
	ref := Reference{id, fmt.Sprintf("%x", sha256.Sum256(body))}
	if err != nil || string(marker) != ref.Checksum+"\n" {
		return Manifest{}, Reference{}, errors.New("review manifest checksum is missing or does not match")
	}
	var m Manifest
	if localstore.DecodeOwned(body, &m) != nil || !m.valid(id) {
		return Manifest{}, Reference{}, errors.New("invalid or unsupported review manifest metadata")
	}
	return m, ref, nil
}

func readMaterialFile(dir *os.Root, ref FileRef) ([]byte, error) {
	body, err := localstore.Read(dir, ref.Path, metadataLimit)
	if err != nil || int64(len(body)) != ref.Size || fmt.Sprintf("%x", sha256.Sum256(body)) != ref.Checksum {
		return nil, fmt.Errorf("review artifact %q is missing or damaged", ref.Path)
	}
	return body, nil
}

func readChanges(dir *os.Root, m Manifest) (Changes, error) {
	body, err := readMaterialFile(dir, m.Artifacts[1])
	if err != nil {
		return Changes{}, err
	}
	var c Changes
	if localstore.DecodeOwned(body, &c) != nil || !matchesStats(c.Complete, m.Complete, m.Schema) ||
		(c.Incremental == nil) != (m.Incremental == nil) ||
		c.Incremental != nil && !matchesStats(*c.Incremental, *m.Incremental, m.Schema) {
		return Changes{}, errors.New("review change metadata does not match the manifest")
	}
	return c, nil
}

func matchesStats(files []gitrepo.DiffFile, expected gitrepo.DiffStats, schema int) bool {
	if files == nil {
		return false
	}
	var stats gitrepo.DiffStats
	seen := make(map[string]bool)
	for _, file := range files {
		path := file.Path
		if file.PathBase64 != "" {
			raw, err := base64.StdEncoding.Strict().DecodeString(file.PathBase64)
			if err != nil || utf8.Valid(raw) || strings.ToValidUTF8(string(raw), "\uFFFD") != file.Path {
				return false
			}
			path = string(raw)
		}
		if path == "" || seen[path] || file.Added < 0 || file.Deleted < 0 ||
			file.Binary && (file.Added != 0 || file.Deleted != 0) {
			return false
		}
		switch file.Classification {
		case "":
			if schema != legacySchema {
				return false
			}
		case "added", "deleted", "modified", "type_changed":
			if schema == legacySchema {
				return false
			}
		default:
			return false
		}
		seen[path] = true
		stats.Add(file)
	}
	return stats == expected
}

func assignmentPaths(files []FileRef) []string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return paths
}

func checkAssignments(root string, expected []FileRef) error {
	files, err := describeAssignments(root, assignmentPaths(expected))
	if err != nil {
		return err
	}
	if !slices.Equal(files, expected) {
		for i, file := range files {
			if file != expected[i] {
				return fmt.Errorf("assignment %q no longer matches its recorded checksum", file.Path)
			}
		}
	}
	return nil
}
