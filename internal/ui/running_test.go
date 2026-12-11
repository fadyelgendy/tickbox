package ui

import (
	"context"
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
	if strings.Contains(ansi.Strip(app.View().Content), "RUNNING") {
		t.Fatal("running pane shown while nothing runs")
	}

	if err := db.StartTimer(ctx, running.ID); err != nil {
		t.Fatalf("StartTimer() error = %v", err)
	}
	app = waitForTasks(t, app, 2)
	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"RUNNING · 1", "▶ Ship the release", "0:00:0", "Build archives for", "✓ 1/3 2 left", "TASK", "SUBTASKS", "PROJECT", app.activeProjectName(), "TIME"} {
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

func TestRunningPaneResizes(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for i := range 4 {
		task := model.Task{ProjectID: 1, Title: "Task", Status: model.StatusTodo}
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
	_, _, _, h := app.paneGeometry()
	if got := app.runningPaneTasks(h); got != 3 {
		t.Fatalf("running pane shows %d tasks, want 3", got)
	}
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: '-', Text: "-"})
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: '-', Text: "-"})
	if got := app.runningPaneTasks(h); got != 1 {
		t.Fatalf("after shrinking, running pane shows %d tasks, want 1", got)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "+2 more") {
		t.Fatal("shrunk pane doesn't count the hidden tasks")
	}
	for range 5 {
		app = applyUpdate(t, app, tea.KeyPressMsg{Code: '+', Text: "+"})
	}
	if got := app.runningPaneTasks(h); got != 3 {
		t.Fatalf("after growing, running pane shows %d tasks, want 3", got)
	}
}
