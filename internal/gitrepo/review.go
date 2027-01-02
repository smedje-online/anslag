package gitrepo

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/smedje-online/anslag/internal/fingerprint"
)

// ResolveBaseline interprets the user's ref in the original repository,
// without loading its configuration into any content or diff command.
func ResolveBaseline(ref string) (string, error) {
	client, err := openGit()
	if err != nil {
		return "", err
	}
	if _, err := client.root(); err != nil {
		return "", err
	}
	out, err := client.run("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil || !objectID.MatchString(gitLine(out)) {
		return "", &Problem{Prerequisite, fmt.Sprintf("Baseline %q does not resolve to an available local Git commit.", ref)}
	}
	return gitLine(out), nil
}

func ValidObjectID(id string) bool { return objectID.MatchString(id) }

// ReviewTrees is valid only inside a review callback. Candidate objects,
// reconstructed trees and all indexes are temporary, outside the real checkout.
type ReviewTrees struct {
	Status    Status
	Candidate string
	client    git
	index     string
}

func WithReviewTrees(baseline string, use func(*ReviewTrees) error) error {
	client, meta, status, err := discover()
	if err != nil {
		return err
	}
	return withSnapshot(client, meta, &status, func(scan git, args []string, temp, root string) error {
		local, err := privateReviewObjects(scan, meta, temp, baseline)
		if err != nil {
			return err
		}
		local.env = append(local.env, "GIT_INDEX_FILE="+filepath.Join(temp, "candidate-index"))
		mode, err := scan.run(append(args, "config", "--type=bool", "--default=true", "--get", "core.filemode")...)
		if err != nil {
			return &Problem{Inspection, "Could not determine Git file mode handling."}
		}
		links, err := scan.run(append(args, "config", "--type=bool", "--default=true", "--get", "core.symlinks")...)
		if err != nil {
			return &Problem{Inspection, "Could not determine Git symbolic link handling."}
		}
		var entries strings.Builder
		status.Identity, err = observeTree(scan, args, status.Head, root, func(dir *os.Root, path, name string, tracked bool, prior treeEntry) (string, error) {
			digest, oid, fileMode, err := captureBlob(local, dir, name, tracked, prior, meta.objectFormat, gitLine(mode) == "true", gitLine(links) == "true")
			if err == nil && oid != "" {
				fmt.Fprintf(&entries, "%s %s\t%s\x00", fileMode, oid, path)
			}
			return digest, err
		})
		if err != nil {
			return &Problem{Inspection, "Cannot capture the review candidate: " + err.Error() + "."}
		}
		if _, err := local.runWithInput(entries.String(), "update-index", "-z", "--index-info"); err != nil {
			return &Problem{Inspection, "Could not build a complete private Git index for the review candidate."}
		}
		candidate, err := writeTree(local)
		if err != nil {
			return err
		}
		// Compare trees with default diff attributes, independent of the
		// checkout, candidate index, user config and repository info files.
		if err := os.Remove(filepath.Join(temp, "info", "attributes")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return &Problem{Internal, "Could not isolate review diff attributes."}
		}
		trees := reviewSources(local, temp)
		status.Root = root
		trees.Status, trees.Candidate = status, candidate
		return use(trees)
	})
}

// WithReviewHistory checks stored comparisons without inspecting HEAD, the
// live index or the working tree. Only local Git objects are used for replay.
func WithReviewHistory(baseline string, use func(*ReviewTrees) error) error {
	client, err := openGit()
	if err != nil {
		return err
	}
	root, err := client.root()
	if err != nil {
		return err
	}
	meta, err := readObjectMetadata(client)
	if err != nil {
		return err
	}
	return withPrivateMetadata(client, meta, root, nil, func(private git, temp, _ string) error {
		local, err := privateReviewObjects(private, meta, temp, baseline)
		if err != nil {
			return err
		}
		return use(reviewSources(local, temp))
	})
}

func privateReviewObjects(client git, meta metadata, temp, baseline string) (git, error) {
	objects := filepath.Join(temp, "objects")
	if err := os.Mkdir(objects, 0700); err != nil {
		return git{}, &Problem{Internal, "Could not create temporary review objects."}
	}
	// Git parses a C-quoted alternate path before splitting the list.
	// Use octal for bytes outside printable ASCII, even on Windows.
	alternate := quoteAlternate(filepath.ToSlash(filepath.Join(meta.commonDir, "objects")))
	client.env = append(append([]string{}, client.env...), "GIT_OBJECT_DIRECTORY="+objects, "GIT_ALTERNATE_OBJECT_DIRECTORIES="+alternate)
	return client, requireBaseline(client, baseline)
}

func reviewSources(client git, temp string) *ReviewTrees {
	client.dir = temp
	client.env = append(client.env, "GIT_WORK_TREE="+temp, "GIT_ATTR_NOSYSTEM=1", "GIT_INDEX_FILE="+filepath.Join(temp, "empty-index"))
	return &ReviewTrees{client: client, index: filepath.Join(temp, "replay-index")}
}

func requireBaseline(client git, id string) error {
	if ValidObjectID(id) {
		kind, err := client.run("cat-file", "-t", id)
		if err == nil && gitLine(kind) == "commit" {
			return nil
		}
	}
	return &Problem{Inspection, "The recorded baseline commit is not available in the local repository."}
}

func quoteAlternate(path string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(path); i++ {
		if b := path[i]; b < 32 || b > 126 || b == '"' || b == '\\' {
			fmt.Fprintf(&out, "\\%03o", b)
		} else {
			out.WriteByte(b)
		}
	}
	out.WriteByte('"')
	return out.String()
}

func captureBlob(client git, dir *os.Root, name string, tracked bool, prior treeEntry, format string, filemode, symlinks bool) (string, string, string, error) {
	var blob hash.Hash = sha1.New() // Git object format, not a review integrity checksum.
	if format == "sha256" {
		blob = sha256.New()
	}
	digest, info, err := observeFile(dir, name, tracked, func(size int64) io.Writer {
		fmt.Fprintf(blob, "blob %d\x00", size)
		return blob
	})
	if err != nil || info == nil {
		return digest, "", "", err
	}
	oid := fmt.Sprintf("%x", blob.Sum(nil))
	mode := "100644"
	switch {
	case info.Mode()&fs.ModeSymlink != 0 || !symlinks && prior.mode == "120000":
		mode = "120000"
	case filemode && info.Mode().Perm()&0100 != 0 || !filemode && prior.mode == "100755":
		mode = "100755"
	}
	if prior.object == oid {
		// The Git object already exists; write-tree verifies index objects.
		return digest, oid, mode, nil
	}
	var reader io.Reader
	if info.Mode()&fs.ModeSymlink != 0 {
		target, err := dir.Readlink(name)
		if err != nil {
			return "", "", "", err
		}
		reader = strings.NewReader(target)
	} else {
		file, err := fingerprint.OpenRegular(dir, name, info)
		if err != nil {
			return "", "", "", err
		}
		defer file.Close()
		reader = file
	}
	// Verify the second read against the raw SHA-256 identity as well as
	// Git's object ID before allowing the blob into the candidate.
	readBack := sha256.New()
	var written bytes.Buffer
	if err := client.readFrom(io.TeeReader(reader, readBack), &written, "hash-object", "-w", "--no-filters", "--stdin"); err != nil ||
		gitLine(written.String()) != oid || !strings.HasSuffix(digest, fmt.Sprintf(":%x", readBack.Sum(nil))) {
		return "", "", "", errors.New("could not capture Git content unchanged")
	}
	return digest, oid, mode, nil
}

func writeTree(client git) (string, error) {
	out, err := client.run("write-tree")
	if err != nil || !ValidObjectID(gitLine(out)) {
		return "", &Problem{Inspection, "Could not write a complete temporary Git tree."}
	}
	return gitLine(out), nil
}

// Replay checks that a stored patch is applicable without touching the
// worktree. Its result can be compared to the recorded Git tree object ID.
func (t *ReviewTrees) Replay(base string, patch io.Reader, nonempty bool) (string, error) {
	if !ValidObjectID(base) {
		return "", &Problem{Inspection, "Invalid source tree identity."}
	}
	replay := t.client
	replay.env = append(append([]string{}, replay.env...), "GIT_INDEX_FILE="+t.index)
	if _, err := replay.run("read-tree", base); err != nil {
		return "", &Problem{Inspection, "Could not reconstruct the source Git tree."}
	}
	if nonempty {
		if err := replay.readFrom(patch, io.Discard, "-c", "core.attributesFile="+os.DevNull,
			"apply", "--cached", "--binary", "--whitespace=nowarn", "-"); err != nil {
			return "", &Problem{Inspection, "The review patch could not be applied to its recorded source tree."}
		}
	}
	return writeTree(replay)
}

type DiffFile struct {
	Path           string `json:"path"`
	PathBase64     string `json:"path_base64,omitempty"`
	Classification string `json:"classification,omitempty"`
	Added          int    `json:"added"`
	Deleted        int    `json:"deleted"`
	Binary         bool   `json:"binary"`
}

type DiffStats struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
	Binary  int `json:"binary_files"`
}

func (s *DiffStats) Add(file DiffFile) {
	s.Files++
	s.Added += file.Added
	s.Deleted += file.Deleted
	if file.Binary {
		s.Binary++
	}
}

func reviewDiffOptions() []string {
	return []string{"-c", "core.attributesFile=" + os.DevNull,
		"diff-tree", "-r", "--no-commit-id", "--no-color", "--no-ext-diff", "--no-textconv",
		"--no-renames", "--submodule=short", "--diff-algorithm=myers"}
}

func (t *ReviewTrees) Diff(base string, out io.Writer) error {
	if !ValidObjectID(base) {
		return &Problem{Inspection, "Invalid source tree identity."}
	}
	if err := t.client.read("", out, append(reviewDiffOptions(), "--binary", "--full-index", "--src-prefix=a/", "--dst-prefix=b/",
		base, t.Candidate, "--")...); err != nil {
		return &Problem{Inspection, "Could not generate the complete Git patch."}
	}
	return nil
}

// Inventory compares the explicit source and reconstructed target using
// the same protected, attribute-independent diff options used for patches.
func (t *ReviewTrees) Inventory(base, target string) ([]DiffFile, DiffStats, error) {
	failure := &Problem{Inspection, "Could not determine the complete Git change inventory."}
	if !ValidObjectID(base) || !ValidObjectID(target) {
		return nil, DiffStats{}, failure
	}
	raw, err := t.client.run(append(reviewDiffOptions(), "--raw", "--numstat", "-z", base, target, "--")...)
	if err != nil {
		return nil, DiffStats{}, failure
	}
	classifications := make(map[string]string)
	for strings.HasPrefix(raw, ":") {
		header, rest, headerOK := strings.Cut(raw, "\x00")
		name, next, nameOK := strings.Cut(rest, "\x00")
		fields := strings.Fields(header)
		if !headerOK || !nameOK || name == "" || classifications[name] != "" ||
			len(fields) != 5 || len(fields[4]) != 1 || !strings.Contains("ADMT", fields[4]) {
			return nil, DiffStats{}, failure
		}
		classifications[name] = classify(fields[4][0])
		raw = next
	}
	files := []DiffFile{}
	var stats DiffStats
	for raw != "" {
		record, next, ok := strings.Cut(raw, "\x00")
		fields := strings.SplitN(record, "\t", 3)
		if !ok || len(fields) != 3 || classifications[fields[2]] == "" {
			return nil, DiffStats{}, failure
		}
		raw = next
		path := fields[2]
		file := DiffFile{Path: strings.ToValidUTF8(path, "\uFFFD"), PathBase64: nonUTF8(path), Classification: classifications[path]}
		delete(classifications, path)
		if fields[0] == "-" && fields[1] == "-" {
			file.Binary = true
		} else {
			var addErr, delErr error
			file.Added, addErr = strconv.Atoi(fields[0])
			file.Deleted, delErr = strconv.Atoi(fields[1])
			if addErr != nil || delErr != nil || file.Added < 0 || file.Deleted < 0 {
				return nil, DiffStats{}, failure
			}
		}
		files = append(files, file)
		stats.Add(file)
	}
	if len(classifications) != 0 {
		return nil, DiffStats{}, failure
	}
	return files, stats, nil
}
