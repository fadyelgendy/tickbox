package ui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// findTextCell locates the terminal (x, y) cell where needle starts in view.
func findTextCell(t *testing.T, view, needle string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(view), "\n") {
		if idx := strings.Index(line, needle); idx >= 0 {
			return lipgloss.Width(line[:idx]), y
		}
	}
	t.Fatalf("could not find %q in rendered view:\n%s", needle, ansi.Strip(view))
	return 0, 0
}

func TestSingleClickRunningTaskOnHomeOpensTaskDetails(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	first := model.Task{ProjectID: 1, Title: "First running task", Notes: "Notes for first", Status: model.StatusTodo}
	second := model.Task{ProjectID: 1, Title: "Second running task", Notes: "Notes for second", Status: model.StatusTodo}
	for _, task := range []*model.Task{&first, &second} {
		if err := db.CreateTask(ctx, task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
		if err := db.StartTimer(ctx, task.ID); err != nil {
			t.Fatalf("StartTimer() error = %v", err)
		}
	}
	app.project = sidebarHome
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 40})

	view := app.View().Content
	// Clicking outside the running rows does not open task details.
	app = applyUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 0})
	if app.taskDetail.open {
		t.Fatal("click outside running table opened task details")
	}

	// Single-clicking the second running row opens that exact task.
	x2, y2 := findTextCell(t, view, "Second running task")
	app, cmd := appUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: x2 + 2, Y: y2})
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if !app.taskDetail.open || app.taskDetail.task.ID != second.ID {
		t.Fatalf("after clicking second row: open=%v id=%d, want %d", app.taskDetail.open, app.taskDetail.task.ID, second.ID)
	}

	// Esc closes task details and returns to Home.
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEscape))
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if app.taskDetail.open || !app.isHome() {
		t.Fatalf("after esc: detailOpen=%v home=%v", app.taskDetail.open, app.isHome())
	}

	// Single-clicking the first running row opens the first task.
	view = app.View().Content
	x1, y1 := findTextCell(t, view, "First running task")
	app, _ = appUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: x1 + 2, Y: y1})
	if !app.taskDetail.open || app.taskDetail.task.ID != first.ID {
		t.Fatalf("after clicking first row: open=%v id=%d, want %d", app.taskDetail.open, app.taskDetail.task.ID, first.ID)
	}
}

func TestTaskDetailsTwoColumnsAndRealtimeAgentStream(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	logDir := t.TempDir()
	stubAgents(t, logDir)
	workDir := t.TempDir()
	if _, err := db.UpdateProjectSettings(ctx, 1, workDir, "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatalf("UpdateProjectSettings() error = %v", err)
	}
	task := model.Task{
		ProjectID: 1,
		Title:     "Refactor sync worker",
		Notes:     "Ensure retries use exponential backoff",
		Priority:  model.PriorityHigh,
		Status:    model.StatusInProgress,
		Subtasks:  []model.Subtask{{Title: "Write tests", Done: true}, {Title: "Deploy"}},
	}
	if err := db.CreateTask(ctx, &task, []string{"backend"}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	if err := db.StartTimer(ctx, task.ID); err != nil {
		t.Fatalf("StartTimer() error = %v", err)
	}
	run, err := startAgentRun(ctx, db, app.dbPath, task.ID, "claude")
	if err != nil {
		t.Fatalf("startAgentRun() error = %v", err)
	}
	if err := os.WriteFile(run.LogPath, []byte("step 1: scanning repository\n"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	app.project = sidebarHome
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 160, Height: 40})

	// Open with Enter from Home.
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if !app.taskDetail.open {
		t.Fatal("Enter on Home did not open task details screen")
	}

	rendered := app.View().Content
	if got := lipgloss.Width(rendered); got != 160 {
		t.Fatalf("width = %d, want 160", got)
	}
	if got := lipgloss.Height(rendered); got != 40 {
		t.Fatalf("height = %d, want 40", got)
	}
	plain := ansi.Strip(rendered)
	for _, want := range []string{
		"TASK DETAILS",
		"CLAUDE CODE",
		"LIVE",
		"Refactor sync worker",
		"Ensure retries use exponential backoff",
		"Write tests",
		"Deploy",
		"#backend",
		"step 1: scanning repository",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("task details screen missing %q:\n%s", want, plain)
		}
	}

	// Verify the two columns sit side by side: TASK DETAILS is to the left of CLAUDE CODE on the same row.
	lx, ly := findTextCell(t, rendered, "TASK DETAILS")
	rx, ry := findTextCell(t, rendered, "CLAUDE CODE")
	if ly != ry || lx >= rx {
		t.Fatalf("expected two columns side by side: left=(%d,%d) right=(%d,%d)", lx, ly, rx, ry)
	}

	// Simulate realtime agent output arriving on disk and refreshing on tick.
	f, err := os.OpenFile(run.LogPath, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("step 2: updating retry loop\n")
	_ = f.Close()

	app, cmd = appUpdate(t, app, refreshTickMsg{})
	for _, msg := range runCommand(t, cmd) {
		if _, ok := msg.(taskDetailLogMsg); ok {
			app = applyUpdate(t, app, msg)
		}
	}
	if plain = ansi.Strip(app.View().Content); !strings.Contains(plain, "step 2: updating retry loop") {
		t.Fatalf("realtime agent output did not appear after tick:\n%s", plain)
	}

	// Tab switches focus between the right and left columns.
	if app.taskDetail.focus != taskDetailRight {
		t.Fatalf("initial focus = %v, want right when agent run exists", app.taskDetail.focus)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	if app.taskDetail.focus != taskDetailLeft {
		t.Fatalf("focus after tab = %v, want left", app.taskDetail.focus)
	}

	// When the task stops running (leaves Home's active list), task details stays open and reloads by ID.
	if err := stopAgentRun(ctx, db, run); err != nil {
		t.Fatal(err)
	}
	if _, err := db.StopTimer(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	// Run the fallback loadTaskDetailByID command triggered by snapshotMsg.
	app, cmd = appUpdate(t, app, loadSnapshot(app.currentFilter())())
	for _, msg := range runCommand(t, cmd) {
		if msg != nil {
			app, _ = appUpdate(t, app, msg)
		}
	}
	if !app.taskDetail.open || app.taskDetail.task.AgentRun == nil || app.taskDetail.task.AgentRun.Status != model.AgentCancelled {
		t.Fatalf("task details did not stay open with stopped run: open=%v run=%+v", app.taskDetail.open, app.taskDetail.task.AgentRun)
	}
}

func TestTaskDetailsIdleQueuedAndNarrowLayout(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "Manual focus session", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.StartTimer(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	app.project = sidebarHome
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app, _ = appUpdate(t, app, specialKey(tea.KeyEnter))

	if plain := ansi.Strip(app.View().Content); !strings.Contains(plain, "No agent output yet") {
		t.Fatalf("idle task details missing empty agent state:\n%s", plain)
	}

	// Narrow layout stacks the two columns cleanly without overflowing bounds.
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 70, Height: 26})
	rendered := app.View().Content
	if got := lipgloss.Width(rendered); got != 70 {
		t.Fatalf("narrow width = %d, want 70", got)
	}
	if got := lipgloss.Height(rendered); got != 26 {
		t.Fatalf("narrow height = %d, want 26", got)
	}
	if !strings.Contains(ansi.Strip(rendered), "TASK DETAILS") || !strings.Contains(ansi.Strip(rendered), "AGENT STREAM") {
		t.Fatalf("narrow layout missing a column:\n%s", ansi.Strip(rendered))
	}

	// Queued agent state renders cleanly on the right column.
	if err := db.SetPendingAgent(ctx, task.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 34})
	app, cmd := appUpdate(t, app, loadSnapshot(app.currentFilter())())
	for _, msg := range runCommand(t, cmd) {
		if msg != nil {
			app, _ = appUpdate(t, app, msg)
		}
	}
	if plain := ansi.Strip(app.View().Content); !strings.Contains(plain, "Claude Code is queued") {
		t.Fatalf("queued agent state missing:\n%s", plain)
	}

	// Mouse clicks switch column focus and clicking "← Back" closes the screen.
	rendered = app.View().Content
	rx, ry := findTextCell(t, rendered, "CLAUDE CODE")
	app = applyUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: rx, Y: ry})
	if app.taskDetail.focus != taskDetailRight {
		t.Fatalf("click on right column: focus=%v, want right", app.taskDetail.focus)
	}
	lx, ly := findTextCell(t, rendered, "TASK DETAILS")
	app = applyUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: lx, Y: ly})
	if app.taskDetail.focus != taskDetailLeft {
		t.Fatalf("click on left column: focus=%v, want left", app.taskDetail.focus)
	}
	bx, by := findTextCell(t, rendered, "← Back")
	app, cmd = appUpdate(t, app, tea.MouseClickMsg{Button: tea.MouseLeft, X: bx, Y: by})
	for _, msg := range runCommand(t, cmd) {
		if msg != nil {
			app = applyUpdate(t, app, msg)
		}
	}
	if app.taskDetail.open {
		t.Fatal("clicking ← Back did not close task details")
	}
}
