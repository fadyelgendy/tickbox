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
	if _, err := db.UpdateProjectSettings(context.Background(), 1, t.TempDir(), "", model.AccessFull); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	// With a source set, the field warns that the agent gets full access.
	if !strings.Contains(ansi.Strip(app.View().Content), "Claude Code · full access") {
		t.Fatal("full access is not flagged in the agent field")
	}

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

	// While the agent works, editing skips the field and shows the run.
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

func TestEditTaskFormAssignsAgent(t *testing.T) {
	app, db := newTestApp(t)
	started, _ := stubAgents(t, t.TempDir())
	ctx := context.Background()
	if _, err := db.UpdateProjectSettings(ctx, 1, t.TempDir(), "", model.AccessFull); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: 1, Title: "Existing task", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	// Editing a task without an agent: the field can be reached and set.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	for i := 0; app.form.field != formAgent; i++ {
		if i > int(formFields) {
			t.Fatal("tab never reached the agent field while editing")
		}
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if !app.form.dirty() {
		t.Fatal("choosing an agent should count as a change")
	}
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if len(*started) != 1 || !strings.Contains(app.toast, "Claude Code is working on it") {
		t.Fatalf("started=%v toast=%q", *started, app.toast)
	}
	if run := app.selectedTask().AgentRun; run == nil || run.Status != model.AgentRunning {
		t.Fatalf("run = %+v", run)
	}

	// While it works, the field is locked and shows the run.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	for i := 0; i < int(formFields); i++ {
		if app.form.field == formAgent {
			t.Fatal("tab reached the agent field while an agent works")
		}
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "Claude Code · working") {
		t.Fatal("locked field doesn't show the running agent")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))

	// Once it has finished, another agent can be chosen again.
	if err := db.FinishAgentRun(ctx, app.selectedTask().AgentRun.ID, model.AgentNeedsReview, "", "", nil); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if app.form.agentLocked() != "" {
		t.Fatalf("field locked after the run finished: %q", app.form.agentLocked())
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))

	// Done tasks can't get an agent.
	if err := db.SetStatus(ctx, task.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if !strings.Contains(app.form.agentLocked(), "done") {
		t.Fatalf("done task not locked: %q", app.form.agentLocked())
	}
}

func TestEditTaskKeepsSubtasks(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "With subtasks", Notes: "Some notes", Status: model.StatusTodo,
		Subtasks: []model.Subtask{{Title: "one"}, {Title: "two", Done: true}}}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if app.form.dirty() {
		t.Fatal("an untouched edit form counts as changed")
	}
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	runCmds(t, app, cmd)
	got, err := db.Task(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Notes != "Some notes" || len(got.Subtasks) != 2 || got.Subtasks[0].Title != "one" || got.Subtasks[0].Done || !got.Subtasks[1].Done {
		t.Fatalf("after saving: notes=%q subtasks=%+v", got.Notes, got.Subtasks)
	}
}
