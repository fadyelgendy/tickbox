package store

import (
	"context"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestRunningTasks(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	timed := newTimerTask(t, s, "Timed")
	started := newTimerTask(t, s, "Started")
	newTimerTask(t, s, "Idle")

	if err := s.StartTimer(ctx, timed.ID); err != nil {
		t.Fatalf("StartTimer() = %v", err)
	}
	// Starting and stopping the timer leaves the task in progress.
	if err := s.StartTimer(ctx, started.ID); err != nil {
		t.Fatalf("StartTimer() = %v", err)
	}
	if _, err := s.StopTimer(ctx, started.ID); err != nil {
		t.Fatalf("StopTimer() = %v", err)
	}

	got, err := s.RunningTasks(ctx)
	if err != nil {
		t.Fatalf("RunningTasks() error = %v", err)
	}
	if len(got) != 2 || got[0].ID != timed.ID || got[1].ID != started.ID {
		t.Fatalf("RunningTasks() = %+v, want timed then started", got)
	}
	if got[0].Running() == nil {
		t.Fatalf("timed task has no running entry: %+v", got[0])
	}
	if got[1].Status != model.StatusInProgress {
		t.Fatalf("started task status = %s", got[1].Status)
	}
}
