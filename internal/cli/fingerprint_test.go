package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/smedje-online/anslag/internal/gitrepo"
	"github.com/smedje-online/anslag/internal/verification"
)

func TestGitTreeFingerprint(t *testing.T) {
	repo := gitFixture(t)
	repo.init()
	repo.write(".gitignore", "*.ignored\n")
	repo.write("tracked", "initial\n")
	repo.write("another", "different\n")
	repo.run("add", ".")
	repo.run("commit", "-qm", "Initial")
	identity := func() string {
		t.Helper()
		status, err := gitrepo.InspectIdentity()
		if err != nil || status.IdentityError != nil || len(status.Identity) != 64 {
			t.Fatalf("identity unavailable: %+v (%v)", status, err)
		}
		return status.Identity
	}
	previous := identity()
	changed := func(label string) {
		t.Helper()
		current := identity()
		if current == previous {
			t.Fatalf("%s did not change identity", label)
		}
		previous = current
	}
	same := func(label string) {
		t.Helper()
		if current := identity(); current != previous {
			t.Fatalf("%s changed identity", label)
		}
	}
	touch := func(name string) {
		t.Helper()
		now := time.Now().Add(-12 * time.Hour)
		if err := os.Chtimes(filepath.Join(repo.root, name), now, now); err != nil {
			t.Fatal(err)
		}
	}
	same("repeated clean scan")
	touch("tracked")
	same("clean mtime only")
	repo.write("not-input.ignored", "ignored")
	same("ignored file")
	repo.write("review/anslag/evidence/demo/log", "unignored evidence")
	same("generated evidence")
	repo.write("tracked", "one\n")
	changed("modified tracked contents")
	touch("tracked")
	same("dirty mtime only")
	repo.write("tracked", "two\n")
	changed("same-length tracked rewrite")
	repo.run("add", "tracked")
	changed("stage tracked edit")
	repo.write("tracked", "three\n")
	changed("unstaged edit over staged edit")
	repo.write("tracked", "four\n")
	repo.run("add", "tracked")
	repo.write("tracked", "three\n")
	changed("staged content changed with identical unstaged contents")
	repo.run("mv", "another", "renamed")
	changed("staged rename")
	repo.run("mv", "renamed", "renamed-again")
	changed("rename destination")
	repo.remove("tracked")
	changed("unstaged deletion")
	repo.run("add", "-u")
	changed("staged deletion")
	repo.write("untracked", "new\n")
	changed("new non-ignored file")
	repo.write("untracked", "NEW\n")
	changed("new file content")
	touch("untracked")
	same("untracked mtime only")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(repo.root, "renamed-again"), 0600); err != nil {
			t.Fatal(err)
		}
		changed("executable bit")
		if err := os.Symlink("untracked", filepath.Join(repo.root, "link")); err != nil {
			t.Fatal(err)
		}
		changed("symlink added")
		repo.run("add", "link")
		changed("symlink staged")
		repo.remove("link")
		if err := os.Symlink("renamed-again", filepath.Join(repo.root, "link")); err != nil {
			t.Fatal(err)
		}
		changed("symlink target changed")
	}
}

func TestChangedExecutableInvalidatesEvidence(t *testing.T) {
	name, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), filepath.Base(name))
	binary, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(executable, binary, 0700); err != nil {
		t.Fatal(err)
	}
	check := optIn(fixtureCheck(t, "check", "record", "run"))
	check.Command = executable
	repo := evidenceFixture(t, "", check)
	first := verifyEvidence(t)
	if again := verifyEvidence(t); again.Results[0].SourceRunID != first.RunID {
		t.Fatalf("did not reuse original executable: %+v", again)
	}
	// Both ELF and PE tolerate appended data. The command still works, but
	// executable identity must change even though the path is unchanged.
	if err := os.WriteFile(executable, append(binary, '\n'), 0700); err != nil {
		t.Fatal(err)
	}
	statusEvidence(t, "STALE")
	changed := verifyEvidence(t)
	if changed.Counts.Executed != 1 || changed.Results[0].Outcome != verification.Pass ||
		readFixtureFile(t, repo.root, "sequence") != "[\"run\"]\n[\"run\"]\n" {
		t.Fatalf("executable content change was not detected: %+v", changed)
	}
}
