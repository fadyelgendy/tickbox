package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func newTimerTask(t *testing.T, s *Store, title string) model.Task {
	t.Helper()
	task := model.Task{ProjectName: "Inbox", Title: title, Status: model.StatusTodo}
	if err := s.CreateTask(context.Background(), &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	return task
}

func TestStartTimerSwitchesTasksAndKeepsHistory(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a, b := newTimerTask(t, s, "A"), newTimerTask(t, s, "B")

	if stopped, err := s.StartTimer(ctx, a.ID); err != nil || stopped != 0 {
		t.Fatalf("StartTimer(a) = %d, %v", stopped, err)
	}
	got, _ := s.Task(ctx, a.ID)
	if got.Status != model.StatusInProgress || got.Running() == nil {
		t.Fatalf("task a after start = %+v", got)
	}
	// Starting again on the same task is a no-op.
	if _, err := s.StartTimer(ctx, a.ID); err != nil {
		t.Fatalf("restart error = %v", err)
	}
	if entries, _ := s.TimeEntries(ctx, a.ID); len(entries) != 1 {
		t.Fatalf("entries after restart = %d, want 1", len(entries))
	}

	if stopped, err := s.StartTimer(ctx, b.ID); err != nil || stopped != a.ID {
		t.Fatalf("StartTimer(b) = %d, %v; want stopped %d", stopped, err, a.ID)
	}
	got, _ = s.Task(ctx, a.ID)
	if got.Running() != nil || len(got.TimeEntries) != 1 || got.TimeEntries[0].EndedAt == nil {
		t.Fatalf("task a should have one finished entry: %+v", got.TimeEntries)
	}
	running, _ := s.RunningEntry(ctx)
	if running == nil || running.TaskID != b.ID {
		t.Fatalf("RunningEntry() = %+v, want task b", running)
	}

	if id, err := s.StopTimer(ctx); err != nil || id != b.ID {
		t.Fatalf("StopTimer() = %d, %v", id, err)
	}
	if running, _ := s.RunningEntry(ctx); running != nil {
		t.Fatalf("timer still running: %+v", running)
	}
	if id, err := s.StopTimer(ctx); err != nil || id != 0 {
		t.Fatalf("StopTimer() with nothing running = %d, %v", id, err)
	}
}

func TestOnlyOneTimerCanRun(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a, b := newTimerTask(t, s, "A"), newTimerTask(t, s, "B")
	ts := timeString(now())
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, a.ID, ts); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, b.ID, ts); err == nil {
		t.Fatal("second running entry was accepted")
	}
}

func TestCompletingTaskStopsTimer(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a := newTimerTask(t, s, "A")
	if _, err := s.StartTimer(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(ctx, a.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	if running, _ := s.RunningEntry(ctx); running != nil {
		t.Fatalf("timer still running after done: %+v", running)
	}
	if _, err := s.StartTimer(ctx, a.ID); !errors.Is(err, ErrTaskDone) {
		t.Fatalf("StartTimer(done) error = %v, want ErrTaskDone", err)
	}

	b := newTimerTask(t, s, "B")
	if _, err := s.StartTimer(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, b.ID)
	got.Status = model.StatusDone
	if err := s.UpdateTask(ctx, &got, nil); err != nil {
		t.Fatal(err)
	}
	if running, _ := s.RunningEntry(ctx); running != nil {
		t.Fatalf("timer still running after edit to done: %+v", running)
	}
}

func TestUndoKeepsTimeEntries(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a := newTimerTask(t, s, "A")
	start := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	end := start.Add(30 * time.Minute)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?, ?, ?)`, a.ID, timeString(start), timeString(end)); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Task(ctx, a.ID)

	// Undoing an edit must not drop the time log.
	if err := s.SetPriority(ctx, a.ID, model.PriorityHigh); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreTask(ctx, before); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, a.ID)
	if got.Priority != model.PriorityNone || len(got.TimeEntries) != 1 {
		t.Fatalf("after undo priority: %+v", got)
	}

	// Undoing a delete brings the time log back.
	if err := s.DeleteTask(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreTask(ctx, before); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Task(ctx, a.ID)
	if len(got.TimeEntries) != 1 || got.TrackedTime(time.Now()) != 30*time.Minute {
		t.Fatalf("after undo delete entries = %+v", got.TimeEntries)
	}
}
