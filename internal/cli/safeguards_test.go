package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestInspectionDoesNotRunGitCallbacks(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write("one.txt", "before\n")
	repo.write("two.txt", "before\n")
	repo.write("three.txt", "before\n")
	repo.write(".gitattributes", "one.txt filter=One.Clean\ntwo.txt filter=Process\nthree.txt diff=external\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	// Each callback only creates a marker inside this isolated fixture.
	repo.write(".git/probe", "#!/bin/sh\nprintf ran > \".git/ran-$1\"\ncase \"$1\" in clean) cat ;; *) exit 1 ;; esac\n")
	repo.write(".git/callbacks.config", "[filter \"One.Clean\"]\n\tclean = ./.git/probe clean\n\tsmudge = ./.git/probe smudge\n\trequired = true\n[filter \"Process\"]\n\tprocess = ./.git/probe process\n")
	repo.run("config", "include.path", "callbacks.config")
	// FSMonitor expects an executable path (not a command with arguments).
	repo.write(".git/monitor", "#!/bin/sh\nprintf ran > .git/ran-monitor\nexit 1\n")
	repo.run("config", "core.fsmonitor", "./.git/monitor")
	repo.run("config", "diff.external.command", "./.git/probe diff")
	repo.run("config", "diff.external.textconv", "./.git/probe textconv")
	repo.run("config", "diff.external", "./.git/probe diff")
	repo.run("config", "core.hooksPath", ".git/custom-hooks")
	repo.write(".git/custom-hooks/post-index-change", "#!/bin/sh\nprintf ran > .git/ran-hook\n")

	for _, path := range []string{"one.txt", "two.txt", "three.txt"} {
		repo.write(path, "after!\n") // Same size: Git must compare content on refresh.
		future := time.Now().Add(2 * time.Second)
		if err := os.Chtimes(filepath.Join(repo.root, path), future, future); err != nil {
			t.Fatal(err)
		}
	}

	files := []string{".git/config", ".git/index", ".git/HEAD"}
	before := readMetadataFiles(t, repo.root, files)
	assertInspectionFailure(t, `"one.txt"`)
	repo.write(".git/info/attributes", "one.txt !filter\n")
	assertInspectionFailure(t, `"two.txt"`)
	assertNoMarkers(t, repo.root, "monitor", "clean", "smudge", "process", "diff", "textconv", "hook")

	// With the external filters inapplicable, the scan still runs without
	// calling the configured monitor, hook or diff helpers.
	repo.write(".git/info/attributes", "one.txt !filter\ntwo.txt !filter\n")
	got := readStatus(t)
	if got.Clean || got.Counts.Modified != 3 {
		t.Fatalf("unexpected status with executable Git settings: %+v", got)
	}
	if after := readMetadataFiles(t, repo.root, files); !reflect.DeepEqual(before, after) {
		t.Fatal("inspection modified original Git metadata")
	}
	assertNoMarkers(t, repo.root, "monitor", "clean", "smudge", "process", "diff", "textconv", "hook")
	repo.remove(".git/info/attributes")

	// Positive control: normal Git status can call these programs with
	// this exact fixture. Ignore the process filter's deliberate failure.
	_, _ = repo.cmd("status", "--porcelain=v2")
	for _, marker := range []string{"monitor", "clean", "process"} {
		if data, err := os.ReadFile(filepath.Join(repo.root, ".git", "ran-"+marker)); err != nil || string(data) != "ran" {
			t.Errorf("Git status did not activate the %s fixture: %q, %v", marker, data, err)
		}
	}
}

func TestInspectionDoesNotRunSubmoduleStatus(t *testing.T) {
	parent := gitFixture(t)
	parent.init()
	parent.write("sub/file", "before\n")
	child := fixture{t, parent.git, filepath.Join(parent.root, "sub")}
	child.init()
	child.run("add", ".")
	child.run("commit", "-qm", "Initial submodule")
	childHead := child.run("rev-parse", "HEAD")
	parent.write(".gitmodules", "[submodule \"sub\"]\n\tpath = sub\n\turl = ./sub\n")
	parent.run("add", ".gitmodules")
	parent.run("update-index", "--add", "--cacheinfo", "160000,"+childHead+",sub")
	parent.run("commit", "-qm", "Add gitlink")
	child.write(".git/monitor", "#!/bin/sh\nprintf ran > .git/ran-monitor\nexit 1\n")
	child.run("config", "core.fsmonitor", "./.git/monitor")
	child.write("file", "after!\n")

	if got := readStatus(t); !got.Clean {
		t.Fatalf("submodule content unexpectedly scanned: %+v", got)
	}
	assertNoMarkers(t, child.root, "monitor")
	parent.run("status", "--porcelain=v2", "--ignore-submodules=none")
	if _, err := os.Stat(filepath.Join(child.root, ".git", "ran-monitor")); err != nil {
		t.Fatalf("normal Git status did not activate the submodule monitor: %v", err)
	}

	child.run("-c", "core.fsmonitor=false", "commit", "-qam", "Move gitlink")
	child.remove(".git/ran-monitor")
	if got := readStatus(t); got.Counts.Modified != 1 || len(got.Changes) != 1 || got.Changes[0].Path != "sub" {
		t.Fatalf("gitlink revision change lost: %+v", got)
	}
	assertNoMarkers(t, child.root, "monitor")
}

func TestMissingObjectDoesNotStartPromisorTransport(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write(".git/probe", "#!/bin/sh\nprintf ran > .git/ran-transport\nexit 1\n")
	repo.run("config", "core.repositoryformatversion", "1")
	repo.run("config", "extensions.partialClone", "origin")
	repo.run("config", "remote.origin.promisor", "true")
	repo.run("config", "remote.origin.url", "ext::./.git/probe")
	repo.run("config", "protocol.ext.allow", "always")
	repo.write(".git/refs/heads/main", strings.Repeat("a", 40)+"\n")
	invokeJSON(t, 1, "status", "status", "--json")
	assertNoMarkers(t, repo.root, "transport")
}

func assertNoMarkers(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(root, ".git", "ran-"+name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("callback %s was executed, or marker stat failed: %v", name, err)
		}
	}
}
