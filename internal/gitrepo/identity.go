package gitrepo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/smedje-online/anslag/internal/fingerprint"
)

const TreeAlgorithm = "anslag-content-tree-v2"

type treeEntry struct {
	path, mode, object, stage string
}

func treeDigest(client git, args []string, head *string, root string) (string, error) {
	return observeTree(client, args, head, root, nil)
}

type fileObserver func(*os.Root, string, string, bool, treeEntry) (string, error)

func observeTree(client git, args []string, head *string, root string, observe fileObserver) (string, error) {
	if head == nil {
		return "", errors.New("a full Git revision is unavailable")
	}
	committed, err := treeEntries(client, args, false, "ls-tree", "-r", "--full-tree", "-z", *head)
	if err != nil {
		return "", err
	}
	staged, err := treeEntries(client, args, true, "ls-files", "--stage", "-z")
	if err != nil {
		return "", err
	}
	// ls-files alone gives an intent-to-add entry the empty blob ID. The
	// cached delta distinguishes that entry from a genuinely staged empty file.
	delta, err := client.run(append(args, "diff-index", "--cached", "--ita-invisible-in-index",
		"--no-ext-diff", "--no-textconv", "--no-renames", "--raw", "-z", *head, "--")...)
	if err != nil {
		return "", errors.New("could not inspect staged changes")
	}
	others, err := client.run(append(args, "ls-files", "--others", "--exclude-standard", "-z")...)
	if err != nil {
		return "", errors.New("could not discover non-ignored untracked paths")
	}
	tracked := make(map[string]bool)
	byPath := make(map[string]treeEntry)
	index := make(map[string]treeEntry)
	for _, entry := range committed {
		tracked[entry.path], byPath[entry.path] = true, entry
	}
	hash := sha256.New()
	fingerprint.Add(hash, TreeAlgorithm, root, *head, "staged-delta", delta)
	blobs := make(map[string]string)
	for _, entry := range staged {
		if observe != nil && entry.stage != "0" {
			return "", errors.New("resolve unmerged index entries before preparing a review")
		}
		index[entry.path] = entry
		tracked[entry.path] = true
		fingerprint.Add(hash, "index", entry.path, entry.mode, entry.object, entry.stage)
		base := byPath[entry.path]
		if entry.mode == base.mode && entry.object == base.object {
			continue
		}
		digest, exists := blobs[entry.object]
		if !exists {
			blob := sha256.New()
			if err := client.read("", blob, append(args, "cat-file", "blob", entry.object)...); err != nil {
				return "", errors.New("could not read staged Git content")
			}
			digest = fmt.Sprintf("%x", blob.Sum(nil))
			blobs[entry.object] = digest
		}
		fingerprint.Add(hash, "staged-content", digest)
	}
	var untracked map[string]bool
	if observe != nil {
		untracked = make(map[string]bool)
	}
	for others != "" {
		path, rest, ok := strings.Cut(others, "\x00")
		if !ok || path == "" {
			return "", errors.New("Git returned an incomplete untracked path")
		}
		others = rest
		if !generatedEvidence(path) {
			if untracked != nil {
				untracked[path] = true
			}
			if _, exists := tracked[path]; !exists {
				tracked[path] = false
			}
		}
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	paths := make([]string, 0, len(tracked))
	for path := range tracked {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	parents := make(map[string]bool)
	for _, path := range paths {
		name, err := filepath.Localize(path)
		if err == nil {
			err = checkParents(dir, filepath.Dir(name), parents)
		}
		if err != nil {
			return "", fmt.Errorf("could not fingerprint Git path %q: %w", path, err)
		}
		var digest string
		if observe == nil || index[path].object == "" && !untracked[path] {
			// A path removed from the index must qualify as untracked
			// before its on-disk bytes can enter a patch. Still hash the
			// HEAD path for evidence: checks may read a local replacement.
			digest, _, err = observeFile(dir, name, tracked[path], nil)
		} else {
			entry := index[path]
			if entry.object == "" {
				entry = byPath[path]
			}
			digest, err = observe(dir, path, name, tracked[path], entry)
		}
		if err != nil {
			return "", fmt.Errorf("could not fingerprint Git path %q: %w", path, err)
		}
		fingerprint.Add(hash, "worktree", path, digest)
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func generatedEvidence(path string) bool {
	return path == "review/anslag/current.json" ||
		strings.HasPrefix(path, "review/anslag/current.json.pending-") ||
		strings.HasPrefix(path, "review/anslag/evidence/") ||
		strings.HasPrefix(path, "review/anslag/reviews/")
}

func treeEntries(client git, args []string, indexed bool, command ...string) ([]treeEntry, error) {
	output, err := client.run(append(args, command...)...)
	if err != nil {
		return nil, errors.New("could not discover tracked Git paths or index entries")
	}
	var entries []treeEntry
	for output != "" {
		line, rest, terminated := strings.Cut(output, "\x00")
		output = rest
		meta, path, hasPath := strings.Cut(line, "\t")
		parts := strings.Fields(meta)
		if !terminated || !hasPath || path == "" || len(parts) != 3 {
			return nil, errors.New("Git returned an incomplete tracked path")
		}
		entry := treeEntry{path: path, mode: parts[0], object: parts[2]}
		switch entry.mode {
		case "100644", "100755", "120000":
		case "160000":
			return nil, errors.New("submodule checkouts are outside working-tree fingerprinting")
		default:
			return nil, errors.New("Git returned an unsupported file mode")
		}
		if indexed {
			entry.object, entry.stage = parts[1], parts[2]
			if len(entry.stage) != 1 || entry.stage[0] < '0' || entry.stage[0] > '3' {
				return nil, errors.New("Git returned an unsupported index stage")
			}
		}
		if !objectID.MatchString(entry.object) {
			return nil, errors.New("invalid Git object identity")
		}
		entries = append(entries, entry)
	}
	// Git's index already has a stable byte ordering by path and stage.
	return entries, nil
}

// Check ancestors before descendants so even the metadata lookup does not
// traverse a known symlink parent. Missing parents can represent deletions.
func checkParents(dir *os.Root, parent string, verified map[string]bool) error {
	if parent == "." || verified[parent] {
		return nil
	}
	if err := checkParents(dir, filepath.Dir(parent), verified); err != nil {
		return err
	}
	info, err := dir.Lstat(parent)
	switch {
	case err == nil && info.Mode()&fs.ModeSymlink != 0:
		return errors.New("a Git path has a symbolic link as a parent")
	case err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR):
		return err
	}
	verified[parent] = true
	return nil
}

// observeFile exposes the same bytes used for identity to the review tree
// builder. A nil writer factory is the ordinary fingerprint-only path.
func observeFile(dir *os.Root, name string, tracked bool, destination func(int64) io.Writer) (string, fs.FileInfo, error) {
	info, err := dir.Lstat(name)
	switch {
	case tracked && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)):
		return "deleted", nil, nil
	case err != nil:
		return "", nil, err
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := dir.Readlink(name)
		if err == nil && destination != nil {
			_, err = io.WriteString(destination(int64(len(target))), target)
		}
		return fmt.Sprintf("link:%x", sha256.Sum256([]byte(target))), info, err
	case info.Mode().IsRegular():
		writer := io.Discard
		if destination != nil {
			writer = destination(info.Size())
		}
		digest, _, err := fingerprint.RegularTo(dir, name, info, writer)
		return fmt.Sprintf("file:%03o:%s", info.Mode().Perm(), digest), info, err
	case tracked && info.IsDir():
		return "directory-replacing-file", nil, nil
	default:
		return "", nil, errors.New("path is not a regular file or symbolic link")
	}
}
