//go:build unix

package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dop-engine/dop/internal/model"
)

// LogEmitter receives a single line emitted by a Runner.
type LogEmitter func(stream model.LogStream, line string)

// StepExecRequest holds everything a Runner needs to execute one step.
type StepExecRequest struct {
	Command string
	Shell   string
	Workdir string
	Env     map[string]string
	Secrets []string
}

// Runner executes a single step. Future runners (http, ssh, etc.) implement this interface.
type Runner interface {
	Type() model.RunnerType
	Execute(ctx context.Context, req StepExecRequest, emit LogEmitter) (exitCode int, err error)
}

// ShellRunner executes shell scripts via `os/exec` with process-group isolation.
type ShellRunner struct{}

func NewShellRunner() *ShellRunner {
	return &ShellRunner{}
}

func (r *ShellRunner) Type() model.RunnerType {
	return model.RunnerTypeShell
}

// DefaultShell resolves the shell executable to use when none is explicitly configured.
func DefaultShell() string {
	if sh := strings.TrimSpace(os.Getenv("SHELL")); sh != "" {
		return sh
	}
	return "/bin/sh"
}

func (r *ShellRunner) Execute(ctx context.Context, req StepExecRequest, emit LogEmitter) (int, error) {
	shell := strings.TrimSpace(req.Shell)
	if shell == "" {
		shell = DefaultShell()
	}

	cmd := exec.Command(shell, "-c", req.Command)
	if req.Workdir != "" {
		cmd.Dir = req.Workdir
	}

	env := os.Environ()
	for k, v := range req.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	cmd.Env = env

	// Put the child in its own process group so cancellation/timeout cleans up all descendants.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return -1, fmt.Errorf("create stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return -1, fmt.Errorf("create stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return -1, fmt.Errorf("start shell command: %w", err)
	}

	// Watch context cancellation and terminate the entire process group cleanly.
	doneWatch := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				pgid := cmd.Process.Pid
				_ = syscall.Kill(-pgid, syscall.SIGTERM)
				select {
				case <-doneWatch:
				case <-time.After(300 * time.Millisecond):
					_ = syscall.Kill(-pgid, syscall.SIGKILL)
				}
			}
		case <-doneWatch:
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		streamLines(stdout, model.LogStreamStdout, req.Secrets, emit)
	}()
	go func() {
		defer wg.Done()
		streamLines(stderr, model.LogStreamStderr, req.Secrets, emit)
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(doneWatch)

	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return exitErr.ExitCode(), waitErr
		}
		return -1, waitErr
	}
	return 0, nil
}

func streamLines(r io.Reader, stream model.LogStream, secrets []string, emit LogEmitter) {
	reader := bufio.NewReaderSize(r, 16*1024)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimRight(line, "\r\n")
			emit(stream, MaskSecrets(line, secrets))
		}
		if err != nil {
			break
		}
	}
}
