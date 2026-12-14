package alert

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps the helper program (powershell) from flashing a console
// window, which it would when started from the desktop app.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
