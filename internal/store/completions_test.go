package store

import (
	"context"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestCompletions(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	empty, err := s.Completions(ctx)
	if err != nil || !empty.Latest.IsZero() || empty.Count != 0 {
		t.Fatalf("Completions() on an empty store = %+v, %v", empty, err)
	}
	a := newTimerTask(t, s, "A")
	if err := s.SetStatus(ctx, a.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	done, _ := s.Completions(ctx)
	if !done.After(empty) {
		t.Fatalf("Completions() after done = %+v, not after %+v", done, empty)
	}

	b := newTimerTask(t, s, "B")
	if _, err := s.DB.ExecContext(ctx, `UPDATE projects SET source_path=? WHERE id=?`, t.TempDir(), b.ProjectID); err != nil {
		t.Fatal(err)
	}
	run, err := s.StartAgentRun(ctx, b.ID, "claude", func(int64) string { return t.TempDir() + "/run.log" })
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Completions(ctx); got.After(done) {
		t.Fatalf("a starting agent run counted as a completion: %+v", got)
	}
	if err := s.FinishAgentRun(ctx, run.ID, model.AgentNeedsReview, "ok", "", nil); err != nil {
		t.Fatal(err)
	}
	finished, _ := s.Completions(ctx)
	if !finished.After(done) {
		t.Fatalf("Completions() after the agent finished = %+v, not after %+v", finished, done)
	}

	// Reopening a task is not a completion.
	if err := s.SetStatus(ctx, a.ID, model.StatusTodo); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Completions(ctx); got.After(finished) {
		t.Fatalf("reopening counted as a completion: %+v", got)
	}

	recent, err := s.RecentFinished(ctx, 5)
	if err != nil || len(recent) != 1 || recent[0] != (Finished{Title: "B", Kind: "needs_review"}) {
		t.Fatalf("RecentFinished() = %+v, %v", recent, err)
	}
}
