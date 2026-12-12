package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestRunningPaneShowsWorkInProgress(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	running := model.Task{ProjectID: 1, Title: "Ship the release", Notes: "Build archives for every platform\nthen upload them", Status: model.StatusTodo,
		Subtasks: []model.Subtask{{Title: "TUI", Done: true}, {Title: "GUI"}, {Title: "Tap"}}}
	idle := model.Task{ProjectID: 1, Title: "Idle task", Status: model.StatusTodo}
	for _, task := range []*model.Task{&running, &idle} {
		if err := db.CreateTask(ctx, task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 180, Height: 40})
	app.project = sidebarHome
	app = waitForTasks(t, app, 0)
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "RUNNING · 0") || !strings.Contains(view, "Nothing is running") {
		t.Fatalf("Home doesn't say nothing runs:\n%s", view)
	}

	if err := db.StartTimer(ctx, running.ID); err != nil {
		t.Fatalf("StartTimer() error = %v", err)
	}
	app = waitForTasks(t, app, 1)
	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"RUNNING · 1", "▶ Ship the release", "0:00:0", "Build archives for", "✓ 1/3 2 left", "TASK", "SUBTASKS", "PROJECT", "Inbox", "TIME"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view is missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "▶ Idle task") {
		t.Fatal("idle task listed as running")
	}
}

func TestShortDescription(t *testing.T) {
	if got := shortDescription("\n\n# Heading  line \nmore"); got != "Heading line" {
		t.Fatalf("shortDescription() = %q", got)
	}
	if got := shortDescription("   "); got != "" {
		t.Fatalf("shortDescription(blank) = %q", got)
	}
}

func TestRunningTableDropsColumnsWhenNarrow(t *testing.T) {
	rows := []runningRow{{title: "Ship it", agent: "Claude Code", subtasks: "✓ 1/3 2 left", project: "tickbox", clock: "0:01:00"}}
	wide := runningTableColumns(rows, 100)
	if wide.agent == 0 || wide.subtasks == 0 || wide.project == 0 {
		t.Fatalf("wide table left out columns: %+v", wide)
	}
	narrow := runningTableColumns(rows, 50)
	if narrow.project != 0 || runningTaskWidth(narrow, 50) < 18 {
		t.Fatalf("narrow table = %+v, task width %d", narrow, runningTaskWidth(narrow, 50))
	}
	if line := ansi.Strip(runningRowLine(rows[0], narrow, 50)); lipgloss.Width(line) != 50 {
		t.Fatalf("row is %d wide, want 50: %q", lipgloss.Width(line), line)
	}
}

func TestHomeShowsStatsAndRunningTasks(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	project := app.projects[0].ID
	for i := range 4 {
		task := model.Task{ProjectID: project, Title: fmt.Sprintf("Task %d", i), Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
		if i < 3 {
			if err := db.StartTimer(ctx, task.ID); err != nil {
				t.Fatalf("StartTimer() error = %v", err)
			}
		}
	}
	app = waitForTasks(t, app, 4)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 40})

	// Up from the first project in the sidebar crosses Agents to Home,
	// which lists only the running tasks.
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app.project = 0
	model, cmd := app.Update(specialKey(tea.KeyUp))
	app = applyUpdate(t, model.(App), cmd())
	if !app.isAgents() {
		t.Fatalf("one step up from first project: project = %d, want Agents", app.project)
	}
	model, cmd = app.Update(specialKey(tea.KeyUp))
	app = applyUpdate(t, model.(App), cmd())
	if !app.isHome() || len(app.tasks) != 3 {
		t.Fatalf("home = %v with %d tasks, want Home with the 3 running", app.isHome(), len(app.tasks))
	}
	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"⌂ Home", "HOME", "OPEN", "DUE TODAY", "OVERDUE", "UPCOMING", "RUNNING · 3", "DONE TODAY", "Task 0"} {
		if !strings.Contains(view, want) {
			t.Fatalf("Home doesn't show %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Task 3") {
		t.Fatal("Home lists a task that isn't running")
	}

	// Projects no longer show the running table.
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = waitForTasks(t, app, 4)
	if view := ansi.Strip(app.View().Content); strings.Contains(view, "RUNNING ·") {
		t.Fatal("a project still shows the running table")
	}
}

func TestRunningTableRowBorders(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for _, title := range []string{"Alpha run", "Beta run"} {
		task := model.Task{ProjectID: 1, Title: title, Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
		if err := db.StartTimer(ctx, task.ID); err != nil {
			t.Fatalf("StartTimer() error = %v", err)
		}
	}
	app.project = sidebarHome
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 40})
	view := ansi.Strip(app.View().Content)
	alphaAt := strings.Index(view, "Alpha run")
	betaAt := strings.Index(view, "Beta run")
	if alphaAt < 0 || betaAt < 0 {
		t.Fatalf("running tasks missing or out of order:\n%s", view)
	}
	sep := strings.Repeat("─", homeMaxWidth)
	lo, hi := min(alphaAt, betaAt), max(alphaAt, betaAt)
	if !strings.Contains(view[lo:hi], sep) {
		t.Fatalf("missing row border between running tasks:\n%s", view)
	}
}
