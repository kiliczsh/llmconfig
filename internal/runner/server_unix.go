//go:build !windows

package runner

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

func setSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func isAddrInUse(err error) bool { return errors.Is(err, syscall.EADDRINUSE) }

// StoppedOnRequest reports whether a process exit was a normal stop: a zero exit
// status, or SIGTERM, which is what Stop sends.
func StoppedOnRequest(err error) bool {
	if err == nil {
		return true
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGTERM
}

func isProcessAlive(proc *os.Process) bool {
	err := proc.Signal(syscall.Signal(0))
	return err == nil
}

func requestStopWindows(_ int) error {
	return nil // not used on unix
}
