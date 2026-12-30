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

const runStamp = "20060102T150405.000000000Z"

func openAnslagDirectory(root string, create bool) (*os.Root, error) {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"review", "anslag"} {
		next, err := openStorageDirectory(dir, name, create)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

func openStorageDirectory(dir *os.Root, name string, create bool) (*os.Root, error) {
	if create {
		if err := dir.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return openDirectory(dir, name)
}

func newRun(dir *os.Root, now time.Time) (*os.Root, string, error) {
	id := now.Format(runStamp) + "-" + strings.ToLower(rand.Text())
	if !validRunID(id) {
		return nil, "", errors.New("could not assign an evidence run identifier")
	}
	if err := dir.Mkdir(id, 0700); err != nil {
		return nil, "", err
	}
	if err := syncRunDirectory(dir); err != nil {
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

func logName(id, stream string) string {
	name := id
	// Some otherwise valid IDs are Windows device names. Very long IDs can
	// exceed filename limits. Use a distinct namespace for these log names.
	if !filepath.IsLocal(name+".stdout.log") || len(name) > 200 {
		name = fmt.Sprintf("~%x", sha256.Sum256([]byte(id)))
	}
	return name + "." + stream + ".log"
}

func openLogs(dir *os.Root, id string, result *Result) (*os.File, *os.File, error) {
	flags := os.O_RDWR | os.O_CREATE | os.O_EXCL
	stdoutName, stderrName := logName(id, "stdout"), logName(id, "stderr")
	stdout, err := dir.OpenFile(stdoutName, flags, 0600)
	if err != nil {
		return nil, nil, err
	}
	result.StdoutLog = stdoutName
	stderr, err := dir.OpenFile(stderrName, flags, 0600)
	if err != nil {
		stdout.Close()
		return nil, nil, err
	}
	result.StderrLog = stderrName
	return stdout, stderr, nil
}
