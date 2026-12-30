package project

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDeclaredFileFingerprintContainment(t *testing.T) {
	root, external := t.TempDir(), t.TempDir()
	for _, path := range []string{filepath.Join(root, "first"), filepath.Join(root, "second"), filepath.Join(external, "secret")} {
		if err := os.WriteFile(path, []byte("same content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"missing", ".", "../outside"} {
		if _, err := FileInputs(root, []string{path}); err == nil {
			t.Fatalf("accepted non-file or nonlocal input %q", path)
		}
	}
	link := filepath.Join(root, "input")
	if err := os.Symlink("first", link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks are unavailable: %v", err)
		}
		t.Fatal(err)
	}
	one, err := FileInputs(root, []string{"input"})
	if err != nil {
		t.Fatal(err)
	}
	replace := func(target string) {
		t.Helper()
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	replace("second")
	two, err := FileInputs(root, []string{"input"})
	if err != nil || one == two {
		t.Fatalf("retargeting a link to identical bytes did not invalidate: %q, %q (%v)", one, two, err)
	}
	outside, err := filepath.Rel(root, filepath.Join(external, "secret"))
	if err != nil {
		t.Fatal(err)
	}
	replace(outside)
	if _, err := FileInputs(root, []string{"input"}); err == nil {
		t.Fatal("accepted a relative symlink escaping the repository")
	}
	replace(filepath.Join(root, "first"))
	if _, err := FileInputs(root, []string{"input"}); err == nil {
		t.Fatal("accepted an absolute symlink")
	}
}
