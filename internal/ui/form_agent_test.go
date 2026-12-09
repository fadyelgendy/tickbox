package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestNewTaskFormAssignsAgent(t *testing.T) {
	app, db := newTestApp(t)
	started, _ := stubAgents(t, t.TempDir()) // only Claude Code is installed
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	openForm := func(app App) App {
		app = applyUpdate(t, app, keyPress("a", 'a'))
		app = typeText(t, app, "Fix login")
		for app.form.field != formAgent {
			app = applyUpdate(t, app, specialKey(tea.KeyTab))
		}
		return app
	}
	app = openForm(app)
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "AGENT") || !strings.Contains(view, "None") {
		t.Fatalf("agent field missing:\n%s", view)
	}
	// Only installed agents are offered: None → Claude Code → None.
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if kind, ok := app.form.agentKind(); !ok || kind.ID != "claude" {
		t.Fatalf("→ chose %v %v, want claude", kind, ok)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "Claude Code · no source") {
		t.Fatal("missing source location is not flagged in the field")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if _, ok := app.form.agentKind(); ok {
		t.Fatal("cycling past the last agent should return to None")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyLeft))

	// Without a source location, saving is refused with a reason.
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || app.screen != screenForm || !strings.Contains(app.errorText, "no source location") {
		t.Fatalf("save without source: cmd=%v screen=%v err=%q", cmd != nil, app.screen, app.errorText)
	}
	if _, err := db.UpdateProjectSettings(context.Background(), 1, t.TempDir(), ""); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)

	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if len(*started) != 1 || (*started)[0] != "claude" {
		t.Fatalf("started = %v", *started)
	}
	if !strings.Contains(app.toast, "Saved Fix login") || !strings.Contains(app.toast, "Claude Code is working on it") {
		t.Fatalf("toast = %q", app.toast)
	}
	task := app.selectedTask()
	if task == nil || task.Title != "Fix login" || task.AgentRun == nil || task.AgentRun.Status != model.AgentRunning {
		t.Fatalf("task = %+v", task)
	}

	// Editing skips the agent field and shows the run instead.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	for i := 0; i < int(formFields); i++ {
		if app.form.field == formAgent {
			t.Fatal("tab reached the agent field while editing")
		}
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "Claude Code · working") {
		t.Fatal("edit form doesn't show the agent run")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))

	// A second task in the same project saves, but its agent can't start
	// while the first one works; the reason is shown.
	app = openForm(app)
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if len(app.tasks) != 2 || !strings.Contains(app.errorText, "Saved, but Claude Code didn't start") {
		t.Fatalf("tasks=%d err=%q", len(app.tasks), app.errorText)
	}

	// Choosing None saves without starting anything.
	app.errorText = ""
	app = openForm(app)
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if len(*started) != 2 || len(app.tasks) != 3 || strings.Contains(app.toast, "working") {
		t.Fatalf("started=%v tasks=%d toast=%q", *started, len(app.tasks), app.toast)
	}
}

func TestNewTaskFormWithNoAgentsInstalled(t *testing.T) {
	app, _ := newTestApp(t)
	stubAgents(t, t.TempDir())
	agentInstalled = func(agent.Kind) bool { return false } // restored by stubAgents
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	for app.form.field != formAgent {
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if _, ok := app.form.agentKind(); ok {
		t.Fatal("an agent was chosen with none installed")
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "None installed") {
		t.Fatal("field doesn't say no agents are installed")
	}
}
