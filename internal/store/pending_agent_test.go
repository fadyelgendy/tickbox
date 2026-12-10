package store

import (
	"context"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestPendingAgentWaitsForTheTaskToStart(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := newTimerTask(t, s, "Queued")
	if err := s.SetPendingAgent(ctx, task.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Task(ctx, task.ID); got.PendingAgent != "claude" {
		t.Fatalf("PendingAgent = %q", got.PendingAgent)
	}
	// Editing the task keeps the queued agent.
	task.Title = "Queued, edited"
	if err := s.UpdateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	// Not started yet: nothing to take.
	if agent, err := s.TakePendingAgent(ctx, task.ID); err != nil || agent != "" {
		t.Fatalf("TakePendingAgent on a todo task = %q, %v", agent, err)
	}
	if _, err := s.StartTimer(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if agent, err := s.TakePendingAgent(ctx, task.ID); err != nil || agent != "claude" {
		t.Fatalf("TakePendingAgent = %q, %v", agent, err)
	}
	if agent, _ := s.TakePendingAgent(ctx, task.ID); agent != "" {
		t.Fatalf("taken twice: %q", agent)
	}

	// Finishing a task drops its queued agent.
	other := newTimerTask(t, s, "Other")
	if err := s.SetPendingAgent(ctx, other.ID, "codex"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(ctx, other.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Task(ctx, other.ID); got.PendingAgent != "" {
		t.Fatalf("done task still has %q queued", got.PendingAgent)
	}
	if err := s.SetPendingAgent(ctx, 9999, "claude"); err == nil {
		t.Fatal("queued an agent on a missing task")
	}
}
