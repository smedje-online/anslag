package gitrepo

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type metadata struct {
	gitDir       string
	commonDir    string
	objectFormat string
	settings     []string
	filters      map[string]bool
}

// These scalar settings affect built-in stat, conversion and ignore handling.
// Never pass through arbitrary configuration or include directives.
const statusSettings = `^core\.(filemode|ignorecase|symlinks|autocrlf|eol|checkroundtripencoding|trustctime|checkstat|excludesfile|attributesfile|precomposeunicode)$`

var objectID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func readMetadata(client git, status *Status) (metadata, error) {
	failure := &Problem{Inspection, "Could not read Git metadata. Check HEAD, the Git configuration, and the repository."}
	var meta metadata
	branch, err := client.run("symbolic-ref", "--quiet", "HEAD")
	switch {
	case err == nil && strings.HasPrefix(branch, "refs/heads/"):
		name := strings.TrimPrefix(gitLine(branch), "refs/heads/")
		status.Branch = &name
	case isGitExit(err, 1):
		status.Detached = true
	default:
		return meta, failure
	}

	head, err := client.run("rev-parse", "--verify", "--quiet", "HEAD")
	switch {
	case err == nil && objectID.MatchString(gitLine(head)):
		full := gitLine(head)
		short := full[:7]
		status.Head, status.ShortHead = &full, &short
	case isGitExit(err, 1) && status.Branch != nil:
		// A missing branch ref is valid; a broken ref is an inspection failure.
		_, err = client.run("show-ref", "--exists", gitLine(branch))
		var missing *gitFailure
		if !errors.As(err, &missing) || missing.exit != 2 {
			return meta, failure
		}
	default:
		return meta, failure
	}

	gitDir, err := client.run("rev-parse", "--path-format=absolute", "--absolute-git-dir")
	if err != nil || !filepath.IsAbs(gitLine(gitDir)) {
		return meta, failure
	}
	meta, err = readObjectMetadata(client)
	if err != nil {
		return meta, err
	}
	meta.gitDir = gitLine(gitDir)

	settings, err := client.configSettings(statusSettings)
	if err != nil {
		return meta, failure
	}
	for _, setting := range settings {
		meta.settings = append(meta.settings, "-c", setting.argument())
	}
	meta.filters, err = readComparisonSettings(client)
	return meta, err
}

func readObjectMetadata(client git) (metadata, error) {
	dir, dirErr := client.run("rev-parse", "--path-format=absolute", "--git-common-dir")
	format, formatErr := client.run("rev-parse", "--show-object-format")
	dir, format = gitLine(dir), gitLine(format)
	if dirErr != nil || formatErr != nil || !filepath.IsAbs(dir) || format != "sha1" && format != "sha256" {
		return metadata{}, &Problem{Inspection, "Could not read the local Git object store metadata."}
	}
	return metadata{commonDir: dir, objectFormat: format}, nil
}

func scan(client git, meta metadata, status *Status, identity, porcelain bool) ([]Change, error) {
	var changes []Change
	err := withSnapshot(client, meta, status, func(client git, args []string, _, worktree string) error {
		if identity {
			status.Identity, status.IdentityError = treeDigest(client, args, status.Head, worktree)
		}
		if !porcelain {
			return nil
		}
		out, err := client.run(append(args, "status", "--porcelain=v2", "-z",
			"--untracked-files=all", "--ignore-submodules=dirty", "--renames")...)
		if err != nil {
			return &Problem{Inspection, "Could not read the complete Git status. Check the index, file permissions, and local Git objects."}
		}
		changes, err = parseChanges(out)
		return err
	})
	return changes, err
}

func withSnapshot(client git, meta metadata, status *Status, inspect func(git, []string, string, string) error) error {
	return withPrivateMetadata(client, meta, status.Root, status.Head, func(client git, dir, worktree string) error {
		if err := copyInspectionFiles(dir, meta); err != nil {
			return &Problem{Inspection, "Could not read the Git index or repository metadata. Check the repository and file permissions."}
		}
		args := append(meta.settings, "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false")
		if status.Head != nil {
			kind, err := client.run(append(args, "cat-file", "-t", "HEAD")...)
			if err != nil || gitLine(kind) != "commit" {
				return &Problem{Inspection, "HEAD does not point to a local Git commit. Check the repository and local Git objects."}
			}
		}
		if err := validateComparison(client, args, meta.filters); err != nil {
			return err
		}
		return inspect(client, args, dir, worktree)
	})
}

func withPrivateMetadata(client git, meta metadata, root string, head *string, use func(git, string, string) error) error {
	tempFailure := &Problem{Internal, "Could not create temporary Git metadata. Check the temporary directory location and permissions."}
	tempRoot, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return tempFailure
	}
	worktree, err := filepath.EvalSymlinks(root)
	if err != nil {
		return &Problem{Inspection, "Could not resolve the Git working tree path."}
	}
	tempRoot, err = filepath.Abs(tempRoot)
	if err != nil {
		return tempFailure
	}
	if rel, err := filepath.Rel(worktree, tempRoot); err == nil &&
		rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return tempFailure
	}
	dir, err := os.MkdirTemp(tempRoot, "anslag-git-")
	if err != nil {
		return tempFailure
	}
	defer os.RemoveAll(dir)

	for _, name := range []string{"refs", "info"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			return tempFailure
		}
	}
	headRef := "ref: refs/heads/anslag-unborn\n"
	if head != nil {
		headRef = *head + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(headRef), 0600); err != nil {
		return tempFailure
	}
	client.dir = root
	client.env = append(client.env,
		"GIT_DIR="+dir, "GIT_WORK_TREE="+root,
		"GIT_OBJECT_DIRECTORY="+filepath.Join(meta.commonDir, "objects"),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	if meta.objectFormat == "sha256" {
		// Repository format is read from the repository's config file during setup.
		config := "[core]\n\trepositoryFormatVersion = 1\n[extensions]\n\tobjectFormat = sha256\n"
		if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0600); err != nil {
			return tempFailure
		}
	}
	return use(client, dir, worktree)
}

var sharedIndex = regexp.MustCompile(`^sharedindex\.([0-9a-f]{40}|[0-9a-f]{64})$`)

func copyInspectionFiles(dir string, meta metadata) error {
	for _, path := range []string{"index", "info/exclude", "info/attributes"} {
		from := meta.commonDir
		if path == "index" {
			from = meta.gitDir
		}
		if err := copyDataFile(filepath.Join(from, path), filepath.Join(dir, path), true); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(meta.gitDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if sharedIndex.MatchString(name) {
			if err := copyDataFile(filepath.Join(meta.gitDir, name), filepath.Join(dir, name), false); err != nil {
				return err
			}
		}
	}
	return nil
}

func copyDataFile(source, target string, optional bool) error {
	_, err := os.Lstat(source)
	if optional && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("Git metadata is not a regular file")
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err = in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	if err := errors.Join(copyErr, out.Close()); err != nil {
		return err
	}
	// Git uses the index mtime to detect potentially racy stat matches.
	return os.Chtimes(target, info.ModTime(), info.ModTime())
}
