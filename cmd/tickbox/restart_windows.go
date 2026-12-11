//go:build windows

package main

import (
	"os"
	"os/exec"

	"github.com/fadyelgendy/tickbox/internal/update"
)

// restart runs the newly installed program in this console and waits for
// it, as Windows can't replace a running process.
func restart() error {
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
