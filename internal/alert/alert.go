// Package alert plays a sound when work finishes: a task is marked done or
// an AI agent finishes its run.
package alert

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/fadyelgendy/tickbox/internal/store"
)

// Enabled reports whether sound alerts are on. TICKBOX_SOUND=off (or 0,
// false, no) turns them off.
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("TICKBOX_SOUND"))) {
	case "off", "0", "false", "no":
		return false
	}
	return true
}

// Source summarises finished work; *store.Store is one.
type Source interface {
	Completions(ctx context.Context) (store.Completions, error)
}

// Watcher spots newly finished work. The first check only records where
// things stand, so opening tickbox doesn't ring for work finished earlier.
type Watcher struct {
	mu    sync.Mutex
	last  store.Completions
	known bool
}

// Check reports whether something finished since the previous check.
func (w *Watcher) Check(ctx context.Context, src Source) bool {
	c, err := src.Completions(ctx)
	if err != nil {
		return false
	}
	return w.Observe(c)
}

// Observe is Check with the completions already loaded.
func (w *Watcher) Observe(c store.Completions) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	rang := w.known && c.After(w.last)
	w.last, w.known = c, true
	return rang
}

// sounds are commands that play a short "done" sound, tried in order.
func sounds() [][]string {
	switch runtime.GOOS {
	case "darwin":
		return [][]string{{"afplay", "/System/Library/Sounds/Glass.aiff"}}
	case "windows":
		return [][]string{{"powershell", "-NoProfile", "-NonInteractive", "-Command", "[System.Media.SystemSounds]::Asterisk.Play(); Start-Sleep -Milliseconds 600"}}
	}
	var out [][]string
	for _, file := range []string{
		"/usr/share/sounds/freedesktop/stereo/complete.oga",
		"/usr/share/sounds/freedesktop/stereo/message.oga",
	} {
		if _, err := os.Stat(file); err == nil {
			out = append(out, []string{"pw-play", file}, []string{"paplay", file})
			break
		}
	}
	return append(out, []string{"canberra-gtk-play", "-i", "complete"})
}

// lookPath and start are replaceable in tests.
var (
	lookPath = exec.LookPath
	start    = func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
)

// Play plays the system's "done" sound without waiting for it to finish.
// It reports false if no sound player was found, so the caller can fall
// back to something else, such as the terminal bell.
func Play() bool {
	for _, command := range sounds() {
		if _, err := lookPath(command[0]); err != nil {
			continue
		}
		if start(command[0], command[1:]...) == nil {
			return true
		}
	}
	return false
}
