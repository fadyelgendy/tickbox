//go:build !windows

package alert

import "os/exec"

func hideWindow(*exec.Cmd) {}
