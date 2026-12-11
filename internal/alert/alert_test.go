package alert

import (
	"errors"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/store"
)

func TestWatcherRingsOnlyForNewCompletions(t *testing.T) {
	var w Watcher
	t0 := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	mark := func(d time.Duration, n int) store.Completions { return store.Completions{Latest: t0.Add(d), Count: n} }
	if w.Observe(mark(0, 3)) {
		t.Fatal("first check rang for work finished before tickbox opened")
	}
	if w.Observe(mark(0, 3)) {
		t.Fatal("rang with nothing new")
	}
	if !w.Observe(mark(time.Minute, 4)) {
		t.Fatal("didn't ring for a new completion")
	}
	if !w.Observe(mark(time.Minute, 5)) {
		t.Fatal("didn't ring for a second completion in the same second")
	}
	// Reopening the latest task moves the mark back: no ring.
	if w.Observe(mark(0, 4)) {
		t.Fatal("rang when a task was reopened")
	}
	if !w.Observe(mark(2*time.Minute, 5)) {
		t.Fatal("didn't ring after completing again")
	}
}

func TestWatcherFirstCompletionEver(t *testing.T) {
	var w Watcher
	w.Observe(store.Completions{})
	if !w.Observe(store.Completions{Latest: time.Now(), Count: 1}) {
		t.Fatal("didn't ring for the first completion")
	}
}

func TestPlayFallsBack(t *testing.T) {
	var started []string
	origLook, origStart := lookPath, start
	t.Cleanup(func() { lookPath, start = origLook, origStart })
	lookPath = func(name string) (string, error) {
		if name == "canberra-gtk-play" || name == "afplay" || name == "powershell" {
			return name, nil
		}
		return "", errors.New("not found")
	}
	start = func(name string, _ ...string) error { started = append(started, name); return nil }
	if !Play() || len(started) != 1 {
		t.Fatalf("Play() started %v", started)
	}
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	if Play() {
		t.Fatal("Play() reported a sound with no player")
	}
}

func TestEnabled(t *testing.T) {
	for value, want := range map[string]bool{"": true, "on": true, "off": false, "0": false, "False": false} {
		t.Setenv("TICKBOX_SOUND", value)
		if got := Enabled(); got != want {
			t.Errorf("TICKBOX_SOUND=%q: Enabled() = %v, want %v", value, got, want)
		}
	}
}
