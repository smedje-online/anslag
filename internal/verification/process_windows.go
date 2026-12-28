package verification

import (
	"errors"
	"os"
	"os/exec"
)

func configureProcess(_ *exec.Cmd) {}

// Killing the direct Windows process may leave descendants running. The
// supervisor closes its own read ends if those descendants keep pipes open.
func terminateProcess(cmd *exec.Cmd) error {
	err := cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}
