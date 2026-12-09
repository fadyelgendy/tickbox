package gui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// FixPath gives an app opened from the macOS Finder or Dock the PATH a
// terminal would have. Those apps start with only /usr/bin:/bin:/usr/sbin:/sbin,
// so agent CLIs installed by Homebrew, npm or their own installers (claude,
// codex, …) would look missing. It asks the user's login shell for its PATH,
// and adds the usual install folders in case that fails.
func FixPath() {
	home, _ := os.UserHomeDir()
	os.Setenv("PATH", mergePath(
		shellPath(os.Getenv("SHELL")),
		os.Getenv("PATH"),
		strings.Join([]string{
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, ".claude", "local"),
			"/opt/homebrew/bin",
			"/usr/local/bin",
		}, string(os.PathListSeparator)),
	))
}

const pathMarker = "__TICKBOX_PATH__"

// shellPath runs shell as an interactive login shell, so it reads the same
// startup files a terminal does, and returns its PATH ("" on failure).
func shellPath(shell string) string {
	if shell == "" {
		shell = "/bin/zsh"
	}
	c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, shell, "-l", "-i", "-c", "printf '"+pathMarker+"%s"+pathMarker+"' \"$PATH\"")
	cmd.Stdin = nil
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return ""
	}
	// Startup files may print their own output; the PATH sits between markers.
	s := string(out)
	start := strings.Index(s, pathMarker)
	if start < 0 {
		return ""
	}
	s = s[start+len(pathMarker):]
	end := strings.Index(s, pathMarker)
	if end < 0 {
		return ""
	}
	return s[:end]
}

// mergePath joins PATH lists in order, dropping empty and repeated entries.
func mergePath(lists ...string) string {
	seen := map[string]bool{}
	var out []string
	for _, list := range lists {
		for _, dir := range filepath.SplitList(list) {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return strings.Join(out, string(os.PathListSeparator))
}
