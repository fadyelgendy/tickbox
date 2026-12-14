package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestAnswerAgentQuestion(t *testing.T) {
	app, db := newTestApp(t)
	stubAgents(t, t.TempDir())
	ctx := context.Background()
	if _, err := db.UpdateProjectSettings(ctx, 1, t.TempDir(), "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: 1, Title: "Pick storage", Status: model.StatusInProgress}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := startAgentRun(ctx, db, "", task.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	q, err := db.AskQuestion(ctx, model.AgentQuestion{TaskID: task.ID, Question: "Which database?", Detail: "Both work.", Options: []string{"SQLite", "Postgres"}, AllowText: true})
	if err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 40})
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "? Pick storage") || !strings.Contains(view, "Needs your answer") {
		t.Fatalf("waiting agent isn't shown:\n%s", view)
	}

	app = applyUpdate(t, app, keyPress("A", 'A'))
	if app.agentDialog.answer == nil {
		t.Fatal("A didn't open the question")
	}
	view = ansi.Strip(app.View().Content)
	for _, want := range []string{"Claude Code needs an answer", "Which database?", "Both work.", "1 SQLite", "2 Postgres"} {
		if !strings.Contains(view, want) {
			t.Fatalf("question dialog is missing %q:\n%s", want, view)
		}
	}
	// ctrl+x switches to stopping the agent; esc closes.
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	if app.agentDialog.answer != nil || len(app.agentDialog.options) == 0 {
		t.Fatal("ctrl+x didn't switch to the agent's options")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))

	// Typing gives an answer of one's own.
	app = applyUpdate(t, app, keyPress("A", 'A'))
	app = typeText(t, app, "Neither")
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	app = runCmds(t, app, cmd)
	got, _ := db.Question(ctx, q.ID)
	if got.Status != model.QuestionAnswered || got.Answer != "Neither" {
		t.Fatalf("question after answering = %+v", got)
	}
	if !strings.Contains(app.toast, "Sent “Neither” to Claude Code") {
		t.Fatalf("toast = %q", app.toast)
	}
	if app.selectedTask().Question != nil {
		t.Fatal("answered question still shown")
	}

	// An approval: y allows.
	approval, _ := db.AskQuestion(ctx, model.AgentQuestion{TaskID: task.ID, Kind: model.QuestionApproval, Question: "Allow Bash?", Detail: "rm -rf build"})
	app = settle(t, app)
	app = applyUpdate(t, app, keyPress("A", 'A'))
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "needs approval") || !strings.Contains(view, "rm -rf build") {
		t.Fatalf("approval dialog:\n%s", view)
	}
	app, cmd = appUpdate(t, app, keyPress("y", 'y'))
	_ = runCmds(t, app, cmd)
	if got, _ := db.Question(ctx, approval.ID); got.Answer != model.AnswerAllow {
		t.Fatalf("approval answer = %q", got.Answer)
	}
}
