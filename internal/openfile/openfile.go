// Package openfile opens files and web links with the system's default
// application.
package openfile

import (
	"errors"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// startCommand launches the opener command; replaced in tests.
var startCommand = func(name string, args ...string) error {
	bin, err := exec.LookPath(name)
	if err != nil {
		return errors.New("can't open here: " + name + " was not found")
	}
	cmd := exec.Command(bin, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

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
	return startCommand(name, args...)
}

// OpenURL opens an http or https webpage in the default browser, without
// waiting for it.
func OpenURL(rawURL string) error {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("not a valid web address")
	}
	name, args := command(parsed.String())
	return startCommand(name, args...)
}
