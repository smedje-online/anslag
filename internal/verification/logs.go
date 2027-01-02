package verification

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/smedje-online/anslag/internal/localstore"
)

const runStamp = "20060102T150405.000000000Z"

func newRun(dir *os.Root, now time.Time) (*os.Root, string, error) {
	id := now.Format(runStamp) + "-" + strings.ToLower(rand.Text())
	if !validRunID(id) {
		return nil, "", fmt.Errorf("could not assign an evidence run identifier")
	}
	if err := dir.Mkdir(id, 0700); err != nil {
		return nil, "", err
	}
	if err := localstore.Sync(dir); err != nil {
		return nil, "", err
	}
	run, err := localstore.OpenDir(dir, id, false)
	return run, id, err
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
