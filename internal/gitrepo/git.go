package gitrepo

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

type ProblemKind int

const (
	Inspection ProblemKind = iota
	Prerequisite
	Internal
)

type Problem struct {
	Kind    ProblemKind
	Message string
}

func (p *Problem) Error() string { return p.Message }

type git struct {
	path string
	dir  string
	env  []string
}

// Keep Git's repository discovery and protected configuration, but drop
// caller overrides for repository paths, config, tracing and helpers.
func openGit() (git, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return git{}, &Problem{Prerequisite, "Install Git 2.43 or later and make sure it is on PATH."}
	}
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch key = strings.ToUpper(key); {
		case strings.HasPrefix(key, "GIT_"), key == "LC_ALL", key == "LANGUAGE":
		default:
			env = append(env, entry)
		}
	}
	env = append(env, "LC_ALL=C", "LANGUAGE=C", "GIT_ALLOW_PROTOCOL=", "GIT_NO_LAZY_FETCH=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1")
	client := git{path: path, env: env}
	version, err := client.run("version")
	if err != nil || !supportedGit(version) {
		return git{}, &Problem{Prerequisite, "Anslag requires Git 2.43 or later. Check which Git executable is on PATH."}
	}
	return client, nil
}

var gitVersion = regexp.MustCompile(`^git version ([0-9]+)\.([0-9]+)\.`)

func supportedGit(output string) bool {
	match := gitVersion.FindStringSubmatch(output)
	if match == nil {
		return false
	}
	major, majorErr := strconv.Atoi(match[1])
	minor, minorErr := strconv.Atoi(match[2])
	return majorErr == nil && minorErr == nil && (major > 2 || major == 2 && minor >= 43)
}

type gitFailure struct {
	exit   int
	stderr string
}

// Keep raw Git diagnostics private: they may contain remote URLs,
// configuration values or terminal control characters.
func (e *gitFailure) Error() string { return fmt.Sprintf("git exit %d", e.exit) }

func (g git) run(args ...string) (string, error) {
	return g.runWithInput("", args...)
}

func (g git) runWithInput(input string, args ...string) (string, error) {
	var out bytes.Buffer
	if err := g.read(input, &out, args...); err != nil {
		return "", err
	}
	return out.String(), nil
}

func (g git) read(input string, out io.Writer, args ...string) error {
	var reader io.Reader
	if input != "" {
		reader = strings.NewReader(input)
	}
	return g.readFrom(reader, out, args...)
}

func (g git) readFrom(input io.Reader, out io.Writer, args ...string) error {
	cmd := exec.Command(g.path, append([]string{"--no-pager", "--no-optional-locks"}, args...)...)
	cmd.Dir, cmd.Env = g.dir, g.env
	cmd.Stdin = input
	var stderr bytes.Buffer
	cmd.Stderr, cmd.Stdout = &stderr, out
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return &gitFailure{exit.ExitCode(), stderr.String()}
	case err != nil:
		return &gitFailure{-1, stderr.String()}
	case stderr.Len() != 0:
		// Git can warn about incomplete results while returning zero.
		return &gitFailure{0, stderr.String()}
	default:
		return nil
	}
}

func isGitExit(err error, code int) bool {
	var failure *gitFailure
	return errors.As(err, &failure) && failure.exit == code && failure.stderr == ""
}

func gitLine(output string) string {
	if runtime.GOOS == "windows" {
		output = strings.ReplaceAll(output, "\r\n", "\n")
	}
	return strings.TrimSuffix(output, "\n")
}

// DiscoverRoot uses the same native discovery and ownership checks as status.
// It does not scan the index or load project-defined verification commands.
func DiscoverRoot() (string, error) {
	client, err := openGit()
	if err != nil {
		return "", err
	}
	return client.root()
}

func (g git) root() (string, error) {
	output, err := g.run("rev-parse", "--show-toplevel")
	if err != nil {
		var failure *gitFailure
		if errors.As(err, &failure) {
			switch {
			case strings.Contains(failure.stderr, "detected dubious ownership"):
				return "", &Problem{Prerequisite, "Git rejected the repository ownership. Check ownership and Git's safety settings."}
			case strings.HasPrefix(failure.stderr, "fatal: not a git repository"),
				strings.HasPrefix(failure.stderr, "fatal: this operation must be run in a work tree"):
				return "", &Problem{Prerequisite, "Run anslag status from a Git working tree."}
			}
		}
		return "", &Problem{Inspection, "Git could not locate the working tree root. Check the repository and Git configuration."}
	}
	root := gitLine(output)
	if !filepath.IsAbs(root) {
		return "", &Problem{Inspection, "Git did not return an absolute working tree root. Check the repository configuration."}
	}
	return root, nil
}
