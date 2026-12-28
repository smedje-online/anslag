package project

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

type reportedOwner struct {
	fs.FileInfo
	uid uint32
}

func (i reportedOwner) Sys() any { return &syscall.Stat_t{Uid: i.uid} }

func TestLinuxTrustRequiresEffectiveOwner(t *testing.T) {
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := trustOwnership("Anslag directory", info); err != nil {
		t.Fatalf("rejected real effective owner: %v", err)
	}
	for _, name := range []string{"Anslag directory", trustName} {
		other := reportedOwner{info, uint32(os.Geteuid()) + 1}
		err := trustOwnership(name, other)
		if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "owned by the effective user") {
			t.Fatalf("accepted simulated ownership of %s: %v", name, err)
		}
	}
}

func TestLinuxTrustRejectsForeignStoreWithoutWriting(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing a fixture to another UID requires a privileged Linux test user")
	}
	for _, target := range []string{".", trustName} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			store := Store{dir: dir}
			root, checksum := t.TempDir(), strings.Repeat("a", 64)
			if err := store.Authorise(root, checksum); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, trustName)
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			owned := filepath.Join(dir, target)
			if err := os.Chown(owned, 1, -1); err != nil {
				t.Skipf("cannot assign a different UID in this environment: %v", err)
			}
			t.Cleanup(func() { _ = os.Chown(owned, 0, -1) })
			state, err := store.State(root, checksum)
			if state != "unavailable" || err == nil || !strings.Contains(err.Error(), "owned by the effective user") {
				t.Fatalf("read a foreign trust record: %q, %v", state, err)
			}
			for _, err := range []error{store.Revoke(root), store.Authorise(root, strings.Repeat("b", 64))} {
				if err == nil || !strings.Contains(err.Error(), "owned by the effective user") {
					t.Fatalf("modified a foreign trust record: %v", err)
				}
			}
			data, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(data, original) {
				t.Fatalf("foreign record changed: %v", err)
			}
			for _, name := range []string{"trust.lock", "trust.json.pending"} {
				if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("unexpected trust artifact %s: %v", name, err)
				}
			}
		})
	}
}
