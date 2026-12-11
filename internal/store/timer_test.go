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

func TestTimersRunInParallel(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a, b := newTimerTask(t, s, "A"), newTimerTask(t, s, "B")

	if err := s.StartTimer(ctx, a.ID); err != nil {
		t.Fatalf("StartTimer(a) = %v", err)
	}
	got, _ := s.Task(ctx, a.ID)
	if got.Status != model.StatusInProgress || got.Running() == nil {
		t.Fatalf("task a after start = %+v", got)
	}
	// Starting again on the same task is a no-op.
	if err := s.StartTimer(ctx, a.ID); err != nil {
		t.Fatalf("restart error = %v", err)
	}
	if entries, _ := s.TimeEntries(ctx, a.ID); len(entries) != 1 {
		t.Fatalf("entries after restart = %d, want 1", len(entries))
	}

	// Starting b leaves a running.
	if err := s.StartTimer(ctx, b.ID); err != nil {
		t.Fatalf("StartTimer(b) = %v", err)
	}
	running, _ := s.RunningEntries(ctx)
	if len(running) != 2 || running[0].TaskID != a.ID || running[1].TaskID != b.ID {
		t.Fatalf("RunningEntries() = %+v, want a and b", running)
	}

	if stopped, err := s.StopTimer(ctx, a.ID); err != nil || !stopped {
		t.Fatalf("StopTimer(a) = %v, %v", stopped, err)
	}
	got, _ = s.Task(ctx, a.ID)
	if got.Running() != nil || len(got.TimeEntries) != 1 || got.TimeEntries[0].EndedAt == nil {
		t.Fatalf("task a should have one finished entry: %+v", got.TimeEntries)
	}
	if got, _ := s.Task(ctx, b.ID); got.Running() == nil {
		t.Fatal("stopping a stopped b too")
	}
	if stopped, err := s.StopTimer(ctx, a.ID); err != nil || stopped {
		t.Fatalf("StopTimer(a) again = %v, %v", stopped, err)
	}
	if n, err := s.StopAllTimers(ctx); err != nil || n != 1 {
		t.Fatalf("StopAllTimers() = %d, %v", n, err)
	}
	if running, _ := s.RunningEntries(ctx); len(running) != 0 {
		t.Fatalf("timers still running: %+v", running)
	}
}

func TestOneRunningSessionPerTask(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a, b := newTimerTask(t, s, "A"), newTimerTask(t, s, "B")
	ts := timeString(now())
	for _, id := range []int64{a.ID, b.ID} {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, id, ts); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, a.ID, ts); err == nil {
		t.Fatal("second running entry on one task was accepted")
	}
}

func TestCompletingTaskStopsTimer(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a := newTimerTask(t, s, "A")
	if err := s.StartTimer(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(ctx, a.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	if running, _ := s.RunningEntries(ctx); len(running) != 0 {
		t.Fatalf("timer still running after done: %+v", running)
	}
	if err := s.StartTimer(ctx, a.ID); !errors.Is(err, ErrTaskDone) {
		t.Fatalf("StartTimer(done) error = %v, want ErrTaskDone", err)
	}

	b := newTimerTask(t, s, "B")
	if err := s.StartTimer(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, b.ID)
	got.Status = model.StatusDone
	if err := s.UpdateTask(ctx, &got, nil); err != nil {
		t.Fatal(err)
	}
	if running, _ := s.RunningEntries(ctx); len(running) != 0 {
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

func TestTimeReportClipsToPeriod(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a, b := newTimerTask(t, s, "A"), newTimerTask(t, s, "B")
	since := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	insert := func(task int64, start, end time.Time) {
		t.Helper()
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?,?,?)`, task, timeString(start), timeString(end)); err != nil {
			t.Fatal(err)
		}
	}
	// Entirely before the period: excluded.
	insert(a.ID, since.Add(-3*time.Hour), since.Add(-2*time.Hour))
	// Straddles the start: only the 30 minutes after midnight count.
	insert(a.ID, since.Add(-30*time.Minute), since.Add(30*time.Minute))
	insert(b.ID, since.Add(time.Hour), since.Add(3*time.Hour))
	// Running on b since 4h in.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?,?)`, b.ID, timeString(since.Add(4*time.Hour))); err != nil {
		t.Fatal(err)
	}

	rows, err := s.TimeReport(ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int64]TimeReportRow{}
	for _, r := range rows {
		byID[r.TaskID] = r
	}
	now := since.Add(5 * time.Hour)
	if r := byID[a.ID]; r.Sessions != 1 || r.Total(now) != 30*time.Minute {
		t.Fatalf("task a = %+v total %v", r, r.Total(now))
	}
	if r := byID[b.ID]; r.Sessions != 2 || r.RunningSince == nil || r.Total(now) != 3*time.Hour {
		t.Fatalf("task b = %+v total %v", r, r.Total(now))
	}

	all, _ := s.TimeReport(ctx, time.Time{})
	for _, r := range all {
		if r.TaskID == a.ID && (r.Sessions != 2 || r.Total(now) != 2*time.Hour) {
			t.Fatalf("all-time task a = %+v total %v", r, r.Total(now))
		}
	}
}
