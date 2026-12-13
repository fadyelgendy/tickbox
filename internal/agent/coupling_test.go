package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func timing(t *testing.T, db *store.Store, taskID int64) bool {
	t.Helper()
	entries, err := db.RunningEntries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.TaskID == taskID {
			return true
		}
	}
	return false
}

// The task runs while its agent does: the agent starting starts the timer,
// and the agent ending for any reason stops it.
func TestAgentRunDrivesTaskTimer(t *testing.T) {
	ctx := context.Background()
	for _, end := range []model.AgentStatus{model.AgentNeedsReview, model.AgentFailed, model.AgentCancelled} {
		f := newFixture(t, nil)
		run := f.newRun(t, "claude")
		if err := f.db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
			t.Fatal(err)
		}
		if !timing(t, f.db, f.task.ID) {
			t.Fatalf("%s: task not timed while its agent runs", end)
		}
		if task, _ := f.db.Task(ctx, f.task.ID); task.Status != model.StatusInProgress {
			t.Fatalf("%s: task status = %s, want in progress", end, task.Status)
		}
		if err := f.db.FinishAgentRun(ctx, run.ID, end, "", "", nil); err != nil {
			t.Fatal(err)
		}
		if timing(t, f.db, f.task.ID) {
			t.Fatalf("%s: task still timed after its agent ended", end)
		}
	}
}

// An agent that finishes with every subtask ticked completes the task, even
// if the task was left open meanwhile.
func TestFinishedRunCompletesTaskWithAllSubtasksDone(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)
	run := f.newRun(t, "claude")
	if err := f.db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.SetSubtaskDone(ctx, f.task.ID, f.task.Subtasks[0].ID, true); err != nil {
		t.Fatal(err)
	}
	// Something reopened it, e.g. a stale edit saved over it.
	if err := f.db.SetStatus(ctx, f.task.ID, model.StatusInProgress); err != nil {
		t.Fatal(err)
	}
	if err := f.db.FinishAgentRun(ctx, run.ID, model.AgentNeedsReview, "done", "", nil); err != nil {
		t.Fatal(err)
	}
	if task, _ := f.db.Task(ctx, f.task.ID); task.Status != model.StatusDone {
		t.Fatalf("task status = %s, want done", task.Status)
	}
}

// Stopping the task stops its agent; starting it again resumes the agent.
func TestStopAndStartTaskStopsAndResumesAgent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)
	run := f.newRun(t, "claude")
	if err := f.db.SetAgentRunSession(ctx, run.ID, "11111111-2222-4333-8444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := f.db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	var stopped []int64
	stop := func(ctx context.Context, db *store.Store, run model.AgentRun) error {
		stopped = append(stopped, run.ID)
		return db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped by you.", nil)
	}
	name, err := StopTask(ctx, f.db, f.task.ID, stop)
	if err != nil || name != "Claude Code" || len(stopped) != 1 || stopped[0] != run.ID {
		t.Fatalf("StopTask = %q, %v; stopped %v", name, err, stopped)
	}
	if timing(t, f.db, f.task.ID) {
		t.Fatal("task still timed after stopping it")
	}

	var resumedFrom int64
	resume := func(ctx context.Context, db *store.Store, dbPath string, prev model.AgentRun) (model.AgentRun, error) {
		resumedFrom = prev.ID
		return db.ResumeAgentRun(ctx, prev.ID, func(id int64) string { return filepath.Join(t.TempDir(), "log") })
	}
	start := func(context.Context, *store.Store, string, int64, string) (model.AgentRun, error) {
		t.Fatal("nothing queued, so nothing should start fresh")
		return model.AgentRun{}, nil
	}
	name, resumed, err := StartTask(ctx, f.db, f.dbPath, f.task.ID, start, resume)
	if err != nil || !resumed || name != "Claude Code" || resumedFrom != run.ID {
		t.Fatalf("StartTask = %q, %v, %v; resumed from %d", name, resumed, err, resumedFrom)
	}
	if !timing(t, f.db, f.task.ID) {
		t.Fatal("task not timed after starting it")
	}

	// A run that finished cleanly isn't resumed by starting the task.
	latest, _ := f.db.LatestAgentRun(ctx, f.task.ID)
	if err := f.db.FinishAgentRun(ctx, latest.ID, model.AgentNeedsReview, "", "", nil); err != nil {
		t.Fatal(err)
	}
	resumedFrom = 0
	if name, resumed, err := StartTask(ctx, f.db, f.dbPath, f.task.ID, start, resume); err != nil || resumed || name != "" || resumedFrom != 0 {
		t.Fatalf("StartTask after review = %q, %v, %v", name, resumed, err)
	}
	if n, names, err := StopAllTasks(ctx, f.db, stop); err != nil || n != 1 || len(names) != 0 {
		t.Fatalf("StopAllTasks = %d, %v, %v", n, names, err)
	}
}

// Ticking every subtask while the agent is still running leaves the task
// open; it is marked done only once the run finishes.
func TestTaskNotDoneWhileAgentRunning(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, nil)
	run := f.newRun(t, "claude")
	if err := f.db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	for _, sub := range f.task.Subtasks {
		completed, err := f.db.SetSubtaskDone(ctx, f.task.ID, sub.ID, true)
		if err != nil {
			t.Fatal(err)
		}
		if completed {
			t.Fatal("task completed while its agent is still running")
		}
	}
	task, _ := f.db.Task(ctx, f.task.ID)
	if task.Status == model.StatusDone {
		t.Fatal("task done while its agent is still running")
	}
	// Saving an edit with everything ticked doesn't finish it either.
	if err := f.db.UpdateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if task, _ := f.db.Task(ctx, f.task.ID); task.Status == model.StatusDone {
		t.Fatal("edited task done while its agent is still running")
	}
	if err := f.db.FinishAgentRun(ctx, run.ID, model.AgentNeedsReview, "done", "", nil); err != nil {
		t.Fatal(err)
	}
	if task, _ := f.db.Task(ctx, f.task.ID); task.Status != model.StatusDone {
		t.Fatalf("task status = %s after the agent finished, want done", task.Status)
	}
}
