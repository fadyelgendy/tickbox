package alert

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/store"
)

type fakeFinished []store.Finished

func (f fakeFinished) RecentFinished(_ context.Context, limit int) ([]store.Finished, error) {
	if len(f) > limit {
		return f[:limit], nil
	}
	return f, nil
}

type failingFinished struct{}

func (failingFinished) RecentFinished(context.Context, int) ([]store.Finished, error) {
	return nil, errors.New("db gone")
}

func TestMessage(t *testing.T) {
	ctx := context.Background()
	title, body := Message(ctx, fakeFinished{{Title: "Ship it", Kind: "needs_review"}}, 1)
	if title != "Agent finished: ready for review" || body != "Ship it" {
		t.Fatalf("one review = %q / %q", title, body)
	}
	if title, _ := Message(ctx, fakeFinished{{Title: "X", Kind: "failed"}}, 1); title != "Agent run failed" {
		t.Fatalf("failed run title = %q", title)
	}
	if title, _ := Message(ctx, fakeFinished{{Title: "X", Kind: "done"}}, 1); title != "Task done" {
		t.Fatalf("done title = %q", title)
	}
	many := fakeFinished{{Title: "A", Kind: "done"}, {Title: "B", Kind: "needs_review"}, {Title: "C", Kind: "failed"}, {Title: "D", Kind: "done"}}
	title, body = Message(ctx, many, 5)
	if title != "TickBox: 5 tasks finished" || body != "Done: A\nReview: B\nFailed: C\nand 2 more" {
		t.Fatalf("five = %q / %q", title, body)
	}
	if _, body := Message(ctx, failingFinished{}, 2); body != "2 tasks finished" {
		t.Fatalf("fallback body = %q", body)
	}
}

func TestObserveCount(t *testing.T) {
	var w Watcher
	t0 := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	w.ObserveCount(store.Completions{Latest: t0, Count: 2})
	if n := w.ObserveCount(store.Completions{Latest: t0.Add(time.Second), Count: 5}); n != 3 {
		t.Fatalf("three finished = %d", n)
	}
	// A reopen and a completion in between: still at least one.
	if n := w.ObserveCount(store.Completions{Latest: t0.Add(2 * time.Second), Count: 5}); n != 1 {
		t.Fatalf("reopen and finish = %d", n)
	}
	if n := w.ObserveCount(store.Completions{Latest: t0.Add(2 * time.Second), Count: 5}); n != 0 {
		t.Fatalf("nothing new = %d", n)
	}
}

func TestNotify(t *testing.T) {
	var got []string
	var gotEnv []string
	origLook, origStart := lookPath, startNotifier
	t.Cleanup(func() { lookPath, startNotifier = origLook, origStart })
	lookPath = func(name string) (string, error) { return name, nil }
	startNotifier = func(env []string, name string, args ...string) error {
		got, gotEnv = append([]string{name}, args...), env
		return nil
	}
	if !Notify(`Task "done"`, "Body") {
		t.Fatal("Notify() found no notifier")
	}
	all := strings.Join(append(got, gotEnv...), "\x00")
	if !strings.Contains(all, `Task "done"`) || !strings.Contains(all, "Body") {
		t.Fatalf("notifier didn't get the text: %q %q", got, gotEnv)
	}
	if runtime.GOOS == "linux" && got[0] != "notify-send" {
		t.Fatalf("linux notifier = %q", got[0])
	}
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	if Notify("a", "b") {
		t.Fatal("Notify() reported success with no notifier")
	}
}
