package verification

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

const (
	outputWorkerArg = "--internal-verification-output"
	outputWorkerEnv = "ANSLAG_INTERNAL_VERIFICATION_OUTPUT"
	outputChunk     = 32 * 1024
	outputLimit     = 500 * time.Millisecond
)

// OutputWorker is the private entry point of the presentation subprocess. A
// blocked OS write (including a Windows console/pipe write) can be stopped by
// terminating this process. It never loads a repository or executes checks.
func OutputWorker(args []string) (int, bool) {
	if len(args) != 1 || args[0] != outputWorkerArg || os.Getenv(outputWorkerEnv) != "1" {
		return 0, false
	}
	if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
		return 1, true
	}
	return 0, true
}

type outputProcess struct {
	cmd   *exec.Cmd
	input *os.File
	wait  <-chan error
}

func startOutput(destination *os.File) (*outputProcess, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	cmd := exec.Command(executable, outputWorkerArg)
	cmd.Env = append(os.Environ(), outputWorkerEnv+"=1")
	cmd.Stdin, cmd.Stdout = reader, destination
	if err := cmd.Start(); err != nil {
		writer.Close()
		return nil, err
	}
	return &outputProcess{cmd, writer, waitProcess(cmd)}, nil
}

func (p *outputProcess) finish(writer <-chan error) error {
	timer := time.NewTimer(outputLimit)
	defer timer.Stop()
	var err error
	select {
	case err = <-p.wait:
	case <-timer.C:
		_ = p.cmd.Process.Kill()
		_ = p.input.Close()
		<-p.wait
		err = errors.New("output destination did not finish within 500ms")
	}
	return errors.Join(err, <-writer)
}

type presentation struct {
	proc   *outputProcess
	chunks chan []byte
	writer chan error
	mu     sync.Mutex
	err    error
}

func startPresentation(destination io.Writer) *presentation {
	if destination == nil {
		return nil
	}
	live := &presentation{}
	file, ok := destination.(*os.File)
	if !ok {
		live.err = errors.New("live output requires an operating-system file destination")
		return live
	}
	live.proc, live.err = startOutput(file)
	if live.err != nil {
		return live
	}
	live.chunks = make(chan []byte, 32)
	live.writer = make(chan error, 1)
	go func() {
		var err error
		for chunk := range live.chunks {
			if _, err = live.proc.input.Write(chunk); err != nil {
				break
			}
		}
		live.proc.input.Close()
		live.writer <- err
	}()
	return live
}

func (p *presentation) offer(data []byte) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(data) != 0 && p.err == nil {
		n := min(len(data), outputChunk)
		select {
		case p.chunks <- append([]byte(nil), data[:n]...):
			data = data[n:]
		default:
			p.err = errors.New("live output buffer filled because the destination did not keep up")
		}
	}
}

func (p *presentation) finish() error {
	if p == nil {
		return nil
	}
	if p.proc == nil {
		return p.err
	}
	close(p.chunks)
	return errors.Join(p.err, p.proc.finish(p.writer))
}

// WriteFinalOutput bounds the final text or diagnostic write when verbose
// output may share a pipe with stdout. It uses no live queue.
func WriteFinalOutput(destination *os.File, data []byte) error {
	proc, err := startOutput(destination)
	if err != nil {
		return err
	}
	writer := make(chan error, 1)
	go func() {
		_, err := proc.input.Write(data)
		writer <- errors.Join(err, proc.input.Close())
	}()
	if err := proc.finish(writer); err != nil {
		return fmt.Errorf("write verification report: %w", err)
	}
	return nil
}
