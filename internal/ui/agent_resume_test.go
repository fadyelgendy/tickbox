package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func TestResumeStoppedAgent(t *testing.T) {
	app, db := newTestApp(t)
	logDir := t.TempDir()
	started, _ := stubAgents(t, logDir)
	var resumed []int64
	oldResume := resumeAgentRun
	resumeAgentRun = func(ctx context.Context, db *store.Store, dbPath string, prev model.AgentRun) (model.AgentRun, error) {
		resumed = append(resumed, prev.ID)
		run, err := db.ResumeAgentRun(ctx, prev.ID, func(int64) string { return logDir + "/run.log" })
		if err != nil {
			return run, err
		}
		return run, db.MarkAgentRunRunning(ctx, run.ID, 1)
	}
	t.Cleanup(func() { resumeAgentRun = oldResume })

	ctx := context.Background()
	if _, err := db.UpdateProjectSettings(ctx, 1, t.TempDir(), "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: 1, Title: "Fix login", Status: model.StatusInProgress}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	run, err := db.StartAgentRun(ctx, task.ID, "claude", func(int64) string { return logDir + "/run.log" })
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetAgentRunSession(ctx, run.ID, "sess-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped by you.", nil); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "resume or run again") {
		t.Fatalf("detail doesn't offer resuming:\n%s", view)
	}

	app = applyUpdate(t, app, keyPress("A", 'A'))
	options := app.agentDialog.options
	if len(options) < 2 || !options[0].resume || options[0].label != "Resume Claude Code" || app.agentDialog.cursor != 0 || options[1].meta != "start over" {
		t.Fatalf("options = %+v cursor = %d", options, app.agentDialog.cursor)
	}
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	app = runCmds(t, app, cmd)
	if len(resumed) != 1 || resumed[0] != run.ID || len(*started) != 0 {
		t.Fatalf("resumed = %v, started = %v", resumed, *started)
	}
	if !strings.Contains(app.toast, "resuming") {
		t.Fatalf("toast = %q", app.toast)
	}
	got := app.selectedTask().AgentRun
	if got == nil || got.ResumedFrom != run.ID || got.SessionID != "sess-1" || !got.Status.Active() {
		t.Fatalf("run after resume = %+v", got)
	}
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "⟳ Resumed") {
		t.Fatalf("detail doesn't show the resumed run:\n%s", view)
	}
}
