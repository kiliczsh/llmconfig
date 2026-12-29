package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/kiliczsh/llmconfig/internal/config"
	"github.com/kiliczsh/llmconfig/internal/dirs"
	"github.com/kiliczsh/llmconfig/internal/state"
)

type serverRunner struct{}

func (r *serverRunner) Start(ctx context.Context, rc *config.RunConfig) (*state.ModelState, error) {
	ms, _, err := StartAttached(ctx, rc)
	return ms, err
}

// StartAttached starts the backend and also returns a channel that receives the
// process's exit result once, for callers that stay alive to supervise it.
func StartAttached(ctx context.Context, rc *config.RunConfig) (*state.ModelState, <-chan error, error) {
	if err := dirs.EnsureDir(filepath.Dir(rc.LogFile)); err != nil {
		return nil, nil, fmt.Errorf("runner: create log dir: %w", err)
	}

	logFile, err := os.OpenFile(rc.LogFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return nil, nil, fmt.Errorf("runner: open log file: %w", err)
	}

	args := BuildArgs(rc)
	cmd := exec.CommandContext(ctx, rc.BinaryPath, args...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	setSysProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, nil, fmt.Errorf("runner: start %s: %w", filepath.Base(rc.BinaryPath), err)
	}

	pid := cmd.Process.Pid
	// Reap the child if it exits while this CLI invocation is still alive.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	logFile.Close()

	ms := &state.ModelState{
		Name:        rc.Config.Name,
		PID:         pid,
		Port:        rc.Config.Server.Port,
		Host:        rc.Config.Server.Host,
		ConfigPath:  rc.Config.FilePath,
		LogFile:     rc.LogFile,
		StartedAt:   time.Now(),
		ProfileName: rc.ProfileName,
		Status:      "running",
		BinaryPath:  rc.BinaryPath,
		Backend:     rc.Backend,
	}

	return ms, exited, nil
}

func (r *serverRunner) Stop(ctx context.Context, ms *state.ModelState, timeout time.Duration) error {
	proc, err := os.FindProcess(ms.PID)
	if err != nil {
		if errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL) {
			return nil
		}
		return err
	}

	defer proc.Release()
	if runtime.GOOS == "windows" {
		if err := requestStopWindows(ms.PID); err != nil {
			return killServer(proc)
		}
	} else if err := proc.Signal(syscall.SIGTERM); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return err
	}

	// Wait up to timeout, then SIGKILL
	deadline := time.After(timeout)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), killServer(proc))
		case <-deadline:
			return killServer(proc)
		case <-ticker.C:
			if !isProcessAlive(proc) {
				return nil
			}
		}
	}
}

func killServer(proc *os.Process) error {
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) && isProcessAlive(proc) {
		return err
	}
	return nil
}

func (r *serverRunner) IsAlive(ms *state.ModelState) bool {
	proc, err := os.FindProcess(ms.PID)
	if err != nil {
		return false
	}
	defer proc.Release()
	return isProcessAlive(proc)
}
