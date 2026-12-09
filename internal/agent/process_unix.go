//go:build !windows

package agent

import (
	"errors"
	"syscall"
)

// detachAttrs starts the runner in its own session, so it keeps running
// after tickbox exits and isn't hit by signals sent to the terminal.
func detachAttrs() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// stopProcess asks the runner and the agent it started to stop. The runner
// leads its own process group, so signalling the group reaches both.
func stopProcess(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGTERM)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// alive reports whether a process with the given ID exists.
func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
