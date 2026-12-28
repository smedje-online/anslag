package verification

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

const drainLimit = time.Second

// waitForCheck owns the stdout/stderr pipes so direct-process exit and
// completion of log capture are separate events on both platforms.
func waitForCheck(ctx context.Context, cmd *exec.Cmd, out, diagnostics io.Writer) (processErr, captureErr error, truncated bool) {
	stdout, childOut, err := os.Pipe()
	if err != nil {
		return nil, err, false
	}
	defer stdout.Close()
	defer childOut.Close()
	stderr, childErr, err := os.Pipe()
	if err != nil {
		return nil, err, false
	}
	defer stderr.Close()
	defer childErr.Close()

	if ctx.Err() != nil {
		return ctx.Err(), nil, false
	}
	cmd.Stdout, cmd.Stderr = childOut, childErr
	if err := cmd.Start(); err != nil {
		return err, nil, false
	}
	_ = childOut.Close()
	_ = childErr.Close()

	var wait <-chan error = waitProcess(cmd)
	copied := make(chan error, 2)
	go copyOutput(copied, stdout, out)
	go copyOutput(copied, stderr, diagnostics)
	pending := 2
	var drain *time.Timer
	defer func() {
		if drain != nil {
			drain.Stop()
		}
	}()
	startDrain := func() <-chan time.Time {
		if drain == nil {
			drain = time.NewTimer(drainLimit)
		}
		return drain.C
	}
	var drainDeadline <-chan time.Time
	cancellation := ctx.Done()
	stopped := false
	stop := func() {
		if !stopped {
			stopped = true
			if err := terminateProcess(cmd); err != nil {
				captureErr = errors.Join(captureErr, fmt.Errorf("stop verification process: %w", err))
			}
		}
	}
	for wait != nil || pending != 0 {
		select {
		case <-cancellation:
			cancellation = nil
			stop()
			drainDeadline = startDrain()
		case processErr = <-wait:
			wait = nil
			if pending != 0 && !truncated {
				drainDeadline = startDrain()
			}
		case err := <-copied:
			pending--
			if err != nil && !(truncated && errors.Is(err, os.ErrClosed)) {
				captureErr = errors.Join(captureErr, err)
				stop()
				drainDeadline = startDrain()
			}
		case <-drainDeadline:
			drainDeadline = nil
			if pending != 0 {
				// Do not rely on the returned exit error: a nonzero exit
				// can mask a descendant holding the pipes open.
				truncated = true
				stop()
				_ = stdout.Close()
				_ = stderr.Close()
			}
		}
	}
	// Both completion events may have been ready at the same time as
	// cancellation. Still terminate the group before returning.
	if ctx.Err() != nil {
		stop()
	}
	if truncated && processErr == nil {
		processErr = errors.New("inherited output pipes did not close before the drain limit")
	}
	return processErr, captureErr, truncated
}

func waitProcess(cmd *exec.Cmd) <-chan error {
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return done
}

func copyOutput(done chan<- error, pipe *os.File, destination io.Writer) {
	_, err := io.Copy(destination, pipe)
	done <- err
}
