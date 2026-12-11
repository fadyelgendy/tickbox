//go:build !windows

package main

import (
	"os"
	"syscall"

	"github.com/fadyelgendy/tickbox/internal/update"
)

// restart replaces this process with the newly installed program, keeping
// the same arguments and terminal.
func restart() error {
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, os.Args, os.Environ())
}
