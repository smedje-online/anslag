package verification

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func newRun(root string) (*os.Root, string, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, "", err
	}
	for _, name := range []string{"review", "anslag", "evidence"} {
		if err := dir.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			dir.Close()
			return nil, "", err
		}
		next, err := openDirectory(dir, name)
		dir.Close()
		if err != nil {
			return nil, "", err
		}
		dir = next
	}
	defer dir.Close()
	id := time.Now().UTC().Format("20060102T150405Z") + "-" + strings.ToLower(rand.Text())
	if err := dir.Mkdir(id, 0700); err != nil {
		return nil, "", err
	}
	run, err := openDirectory(dir, id)
	return run, id, err
}

func openDirectory(dir *os.Root, name string) (*os.Root, error) {
	info, err := dir.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q must be a directory, not a link or file", name)
	}
	next, err := dir.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, err := next.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		next.Close()
		return nil, fmt.Errorf("%q changed while opening the log directory", name)
	}
	return next, nil
}

func openLogs(dir *os.Root, id string, result *Result) (*os.File, *os.File, error) {
	name := id
	// Some otherwise valid IDs are Windows device names. Very long IDs can
	// exceed filename limits. Use a distinct namespace for these log names.
	if !filepath.IsLocal(name+".stdout.log") || len(name) > 200 {
		name = fmt.Sprintf("~%x", sha256.Sum256([]byte(id)))
	}
	flags := os.O_RDWR | os.O_CREATE | os.O_EXCL
	stdout, err := dir.OpenFile(name+".stdout.log", flags, 0600)
	if err != nil {
		return nil, nil, err
	}
	result.StdoutLog = name + ".stdout.log"
	stderr, err := dir.OpenFile(name+".stderr.log", flags, 0600)
	if err != nil {
		stdout.Close()
		return nil, nil, err
	}
	result.StderrLog = name + ".stderr.log"
	return stdout, stderr, nil
}
