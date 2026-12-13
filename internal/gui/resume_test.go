package gui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func TestResumeAgent(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	logDir := t.TempDir()
	var resumed []int64
	old := resumeAgentRun
	resumeAgentRun = func(ctx context.Context, db *store.Store, dbPath string, prev model.AgentRun) (model.AgentRun, error) {
		resumed = append(resumed, prev.ID)
		return db.ResumeAgentRun(ctx, prev.ID, func(int64) string { return filepath.Join(logDir, "run.log") })
	}
	t.Cleanup(func() { resumeAgentRun = old })

	ctx := context.Background()
	project, err := db.ProjectByName(ctx, "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateProjectSettings(ctx, project.ID, t.TempDir(), "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: project.ID, Title: "Fix login", Status: model.StatusInProgress}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResumeAgent(task.ID); err == nil {
		t.Fatal("resumed a task no agent has worked on")
	}
	run, err := db.StartAgentRun(ctx, task.ID, "claude", func(int64) string { return filepath.Join(logDir, "run.log") })
	if err != nil {
		t.Fatal(err)
	}
	_ = db.SetAgentRunSession(ctx, run.ID, "sess")
	_ = db.FinishAgentRun(ctx, run.ID, model.AgentFailed, "", "The agent process ended unexpectedly.", nil)

	msg, err := s.ResumeAgent(task.ID)
	if err != nil || !strings.Contains(msg, "resuming") || len(resumed) != 1 || resumed[0] != run.ID {
		t.Fatalf("ResumeAgent = %q, %v (resumed %v)", msg, err, resumed)
	}
}
