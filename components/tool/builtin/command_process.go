package builtin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	commandOutputLimit = 8 * 1024
	commandRunTimeout  = 120 * time.Second
	// CommandExecutorTimeout leaves time for process cleanup and JSON encoding.
	CommandExecutorTimeout              = 150 * time.Second
	ErrUnsupportedCommand  builtinError = "unsupported command; only go test ./... is allowed"
	ErrCommandNotStarted   builtinError = "command could not be started"
	ErrCommandInterrupted  builtinError = "command interrupted; effects may be unknown"
)

type RunCommandOutput struct {
	ExitCode  int    `json:"exit_code"`
	Passed    bool   `json:"passed"`
	Output    string `json:"output"`
	Truncated bool   `json:"truncated"`
}

// Capture a bounded prefix while continuing to drain the process pipes.
// os/exec serializes writes when Stdout and Stderr share the same comparable writer.
type commandCapture struct {
	data      []byte
	truncated bool
}

func (c *commandCapture) Write(p []byte) (int, error) {
	n := len(p)
	remaining := commandOutputLimit - len(c.data)
	if n > remaining {
		c.truncated = true
		p = p[:remaining]
	}
	c.data = append(c.data, p...)
	return n, nil
}

func goTestArgs(command string) ([]string, error) {
	if command != "go test ./..." {
		return nil, ErrUnsupportedCommand
	}
	return []string{"test", "-count=1", "-timeout=90s", "./..."}, nil
}

// Inherit only selected operator environment values. Offline dependency resolution
// is a Go configuration, not a network sandbox for the executed test code.
func goTestEnv() []string {
	env := []string{"GOENV=off", "GOFLAGS=", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "GOVCS=*:off", "GOWORK=off", "CGO_ENABLED=0", "GIT_TERMINAL_PROMPT=0"}
	for _, name := range []string{"PATH", "HOME", "TMPDIR", "GOCACHE", "GOMODCACHE", "GOPATH"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

// runCommandProcess is only called with trusted executable/args in production.
// Unix process group cancellation covers ordinary Go compiler/test descendants.
// It does not contain a process that deliberately escapes the group.
func runCommandProcess(ctx context.Context, dir, executable string, args, env []string) (RunCommandOutput, error) {
	if err := ctx.Err(); err != nil {
		return RunCommandOutput{}, err
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	capture := &commandCapture{}
	cmd.Stdout, cmd.Stderr = capture, capture
	if err := cmd.Start(); err != nil {
		return RunCommandOutput{}, fmt.Errorf("%w: %w", ErrCommandNotStarted, err)
	}
	err := cmd.Wait()
	if ctx.Err() != nil {
		return RunCommandOutput{}, ctx.Err()
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() < 0 {
			return RunCommandOutput{}, fmt.Errorf("%w: %w", ErrCommandInterrupted, err)
		}
		code = exit.ExitCode()
	}
	return RunCommandOutput{
		ExitCode:  code,
		Passed:    code == 0,
		Output:    strings.ToValidUTF8(string(capture.data), "?"),
		Truncated: capture.truncated,
	}, nil
}
