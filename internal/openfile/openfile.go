// Package openfile opens a file with the system's default application.
package openfile

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
)

// command is the program and arguments that open path on this system.
func command(path string) (string, []string) {
	switch runtime.GOOS {
	case "darwin":
		return "open", []string{path}
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", path}
	}
	return "xdg-open", []string{path}
}

// Open opens path with the default application, without waiting for it.
func Open(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	name, args := command(path)
	bin, err := exec.LookPath(name)
	if err != nil {
		return errors.New("can't open files here: " + name + " was not found")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
