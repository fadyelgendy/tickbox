package store

import (
	"context"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestTickingLastSubtaskCompletesTask(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "parent", Status: model.StatusInProgress,
		Subtasks: []model.Subtask{{Title: "a"}, {Title: "b"}}}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.StartTimer(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, task.ID)
	first, second := got.Subtasks[0].ID, got.Subtasks[1].ID

	if completed, err := s.SetSubtaskDone(ctx, task.ID, first, true); err != nil || completed {
		t.Fatalf("first tick: completed=%v err=%v", completed, err)
	}
	if got, _ = s.Task(ctx, task.ID); got.Status != model.StatusInProgress {
		t.Fatalf("status after one of two = %s", got.Status)
	}
	completed, err := s.SetSubtaskDone(ctx, task.ID, second, true)
	if err != nil || !completed {
		t.Fatalf("last tick: completed=%v err=%v", completed, err)
	}
	got, _ = s.Task(ctx, task.ID)
	if got.Status != model.StatusDone || got.CompletedAt == nil {
		t.Fatalf("task not done: %+v", got)
	}
	if running, _ := s.RunningEntries(ctx); len(running) != 0 {
		t.Fatal("timer still running after auto-complete")
	}

	// Unticking leaves the task done; reopening and ticking again completes it.
	if completed, _ := s.SetSubtaskDone(ctx, task.ID, second, false); completed {
		t.Fatal("untick reported completion")
	}
	if err := s.SetStatus(ctx, task.ID, model.StatusTodo); err != nil {
		t.Fatal(err)
	}
	if completed, _ := s.SetSubtaskDone(ctx, task.ID, second, true); !completed {
		t.Fatal("re-ticking the last subtask didn't complete the task")
	}
}

func TestEditTickingLastSubtaskCompletesTask(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "parent", Status: model.StatusTodo,
		Subtasks: []model.Subtask{{Title: "a", Done: true}, {Title: "b"}}}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	task.Subtasks = []model.Subtask{{Title: "a", Done: true}, {Title: "b", Done: true}}
	if err := s.UpdateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Task(ctx, task.ID)
	if got.Status != model.StatusDone {
		t.Fatalf("status = %s, want done", got.Status)
	}

	// A task reopened with everything ticked stays open when edited.
	if err := s.SetStatus(ctx, task.ID, model.StatusTodo); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Task(ctx, task.ID)
	got.Title = "renamed"
	if err := s.UpdateTask(ctx, &got, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Task(ctx, task.ID); got.Status != model.StatusTodo {
		t.Fatalf("reopened task closed by an edit: %s", got.Status)
	}

	// A task without subtasks is never completed by an edit.
	plain := model.Task{ProjectName: "Inbox", Title: "plain", Status: model.StatusTodo}
	if err := s.CreateTask(ctx, &plain, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTask(ctx, &plain, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Task(ctx, plain.ID); got.Status == model.StatusDone {
		t.Fatal("task without subtasks marked done")
	}
}
