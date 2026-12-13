package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func stubSkills(t *testing.T) {
	t.Helper()
	old := listSkills
	listSkills = func(string) []agent.Skill {
		return []agent.Skill{
			{Name: "frontend-engineer", Description: "Builds polished UI", Path: "/s/frontend-engineer/SKILL.md", Scope: "user"},
			{Name: "go-reviewer", Description: "Reviews Go code", Path: "/s/go-reviewer/SKILL.md", Scope: "user"},
		}
	}
	t.Cleanup(func() { listSkills = old })
}

func TestFormPicksSkills(t *testing.T) {
	app, db := newTestApp(t)
	stubSkills(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app = typeText(t, app, "Build settings page")
	for app.form.field != formSkills {
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "SKILLS") {
		t.Fatalf("skills field missing:\n%s", view)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if !app.form.skillPick.open {
		t.Fatal("enter did not open the skill picker")
	}
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "Skills for the agent") || !strings.Contains(view, "frontend-engineer") {
		t.Fatalf("picker view:\n%s", view)
	}
	app = typeText(t, app, "front")
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.form.skillPick.open || len(app.form.skills) != 1 || app.form.skills[0] != "frontend-engineer" {
		t.Fatalf("skills = %v open = %v", app.form.skills, app.form.skillPick.open)
	}
	if app.screen != screenForm {
		t.Fatal("esc in the picker closed the form")
	}
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	tasks, err := db.Tasks(context.Background(), store.TaskFilter{View: store.ViewAll})
	if err != nil || len(tasks) != 1 || strings.Join(tasks[0].Skills, ",") != "frontend-engineer" {
		t.Fatalf("saved tasks = %+v err = %v", tasks, err)
	}

	// Editing keeps them, and backspace on the field removes the last one.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if app.screen != screenForm || strings.Join(app.form.skills, ",") != "frontend-engineer" {
		t.Fatalf("edit form skills = %v", app.form.skills)
	}
	for app.form.field != formSkills {
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	app = applyUpdate(t, app, specialKey(tea.KeyBackspace))
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	_ = runCmds(t, app, cmd)
	task, _ := db.Task(context.Background(), tasks[0].ID)
	if len(task.Skills) != 0 {
		t.Fatalf("skills after edit = %v", task.Skills)
	}
}

func TestAgentDialogPicksSkills(t *testing.T) {
	app, db := newTestApp(t)
	stubSkills(t)
	stubAgents(t, t.TempDir())
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "Build UI", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateProjectSettings(ctx, 1, t.TempDir(), "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("A", 'A'))
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "SKILLS") {
		t.Fatalf("dialog lacks skills:\n%s", view)
	}
	app = applyUpdate(t, app, keyPress("s", 's'))
	if !app.agentDialog.skillPick.open {
		t.Fatal("s did not open the skill picker")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if !app.agentDialog.open || strings.Join(app.agentDialog.skills, ",") != "go-reviewer" {
		t.Fatalf("dialog open = %v skills = %v", app.agentDialog.open, app.agentDialog.skills)
	}
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	_ = runCmds(t, app, cmd)
	got, _ := db.Task(ctx, task.ID)
	if strings.Join(got.Skills, ",") != "go-reviewer" || got.PendingAgent != "claude" {
		t.Fatalf("task = skills %v pending %q", got.Skills, got.PendingAgent)
	}
}
