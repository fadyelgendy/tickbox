package ui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func kanbanTestApp(t *testing.T) (App, *store.Store, [3]model.Task, int64, int64) {
	t.Helper()
	app, db := newTestApp(t)
	ctx := context.Background()

	p1 := app.projects[0].ID // Inbox
	p2, err := db.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := db.UpdateProjectSettings(ctx, p1, dir, "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}

	yesterday := time.Now().AddDate(0, 0, -1)
	today := time.Now()

	tTodo := model.Task{
		ProjectID: p1,
		Title:     "Write board specs",
		Priority:  model.PriorityHigh,
		Status:    model.StatusTodo,
		DueAt:     &yesterday,
		Subtasks:  []model.Subtask{{Title: "Draft", Done: true}, {Title: "Review"}},
	}
	if err := db.CreateTask(ctx, &tTodo, []string{"design"}); err != nil {
		t.Fatal(err)
	}
	tProg := model.Task{
		ProjectID: p2.ID,
		Title:     "Implement columns",
		Priority:  model.PriorityMedium,
		Status:    model.StatusInProgress,
		DueAt:     &today,
	}
	if err := db.CreateTask(ctx, &tProg, []string{"dev"}); err != nil {
		t.Fatal(err)
	}
	tDone := model.Task{
		ProjectID: p2.ID,
		Title:     "Ship release notes",
		Priority:  model.PriorityLow,
		Status:    model.StatusDone,
	}
	if err := db.CreateTask(ctx, &tDone, []string{"docs"}); err != nil {
		t.Fatal(err)
	}

	app.project = sidebarHome
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	for _, msg := range runCommand(t, loadSnapshot(app.currentFilter())) {
		app = applyUpdate(t, app, msg)
	}
	return app, db, [3]model.Task{tTodo, tProg, tDone}, p1, p2.ID
}

func flushCmd(t *testing.T, app App, cmd tea.Cmd) App {
	t.Helper()
	for _, msg := range runCommand(t, cmd) {
		if msg == nil {
			continue
		}
		app = applyUpdate(t, app, msg)
		// Reload snapshot without blocking on the 3s toast expiry tick.
		switch msg.(type) {
		case actionDoneMsg, undoDoneMsg, savedMsg, projectSavedMsg, tagSavedMsg:
			for _, m2 := range runCommand(t, loadSnapshot(app.currentFilter())) {
				if m2 != nil {
					app = applyUpdate(t, app, m2)
				}
			}
		}
	}
	return app
}

func TestHomeKanbanButtonClickAndKeyOpen(t *testing.T) {
	app, _, _, _, _ := kanbanTestApp(t)

	plain := ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "Kanban board") {
		t.Fatalf("Home screen missing Kanban board button:\n%s", plain)
	}

	// Find the exact cell coordinates of the Kanban board button on Home and click it.
	lines := strings.Split(plain, "\n")
	clickX, clickY := -1, -1
	for y, line := range lines {
		if idx := strings.Index(line, "Kanban board"); idx >= 0 {
			clickX = lipgloss.Width(line[:idx]) + 2
			clickY = y
			break
		}
	}
	if clickX < 0 {
		t.Fatalf("could not locate Kanban board button coordinates")
	}
	app, cmd := appUpdate(t, app, tea.MouseClickMsg{X: clickX, Y: clickY, Button: tea.MouseLeft})
	app = flushCmd(t, app, cmd)
	if !app.kanban.open {
		t.Fatalf("clicking Kanban board button at (%d,%d) did not open Kanban", clickX, clickY)
	}

	boardPlain := ansi.Strip(app.View().Content)
	for _, want := range []string{"Kanban board", "TO DO", "IN PROGRESS", "DONE", "Write board specs", "Implement columns", "Ship release notes"} {
		if !strings.Contains(boardPlain, want) {
			t.Fatalf("Kanban board missing %q:\n%s", want, boardPlain)
		}
	}

	// Esc returns to Home.
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEscape))
	app = flushCmd(t, app, cmd)
	if app.kanban.open || !app.isHome() {
		t.Fatalf("esc did not return to Home: kanban=%v isHome=%v", app.kanban.open, app.isHome())
	}

	// Pressing K on Home opens Kanban again.
	app, cmd = appUpdate(t, app, keyPress("K", 'K'))
	app = flushCmd(t, app, cmd)
	if !app.kanban.open {
		t.Fatal("pressing K on Home did not open Kanban")
	}
}

func TestKanbanMoveCardsAgentCouplingAndUndo(t *testing.T) {
	app, db, tasks, _, _ := kanbanTestApp(t)
	ctx := context.Background()

	// Stub agent start/stop so moving cards exercises real coupling without spawning CLIs.
	oldStart, oldStop := startAgentRun, stopAgentRun
	var startedIDs, stoppedIDs []int64
	startAgentRun = func(ctx context.Context, db *store.Store, dbPath string, taskID int64, kindID string) (model.AgentRun, error) {
		startedIDs = append(startedIDs, taskID)
		run, err := db.StartAgentRun(ctx, taskID, kindID, func(int64) string { return t.TempDir() + "/log" })
		if err != nil {
			return model.AgentRun{}, err
		}
		if err := db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
			return model.AgentRun{}, err
		}
		return db.AgentRun(ctx, run.ID)
	}
	stopAgentRun = func(ctx context.Context, db *store.Store, run model.AgentRun) error {
		stoppedIDs = append(stoppedIDs, run.TaskID)
		return db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped", nil)
	}
	t.Cleanup(func() {
		startAgentRun, stopAgentRun = oldStart, oldStop
	})

	// Queue an agent on the To do task.
	if err := db.SetPendingAgent(ctx, tasks[0].ID, "claude"); err != nil {
		t.Fatal(err)
	}

	// Open Kanban board.
	app, cmd := appUpdate(t, app, keyPress("K", 'K'))
	app = flushCmd(t, app, cmd)

	// Selected task should be tasks[0] in column 0 (To do).
	sel := app.selectedTask()
	if sel == nil || sel.ID != tasks[0].ID {
		t.Fatalf("initial selected = %+v, want %d", sel, tasks[0].ID)
	}

	// Press ] to move card right from To do -> In progress.
	app, cmd = appUpdate(t, app, keyPress("]", ']'))
	app = flushCmd(t, app, cmd)
	if app.kanban.col != 1 {
		t.Fatalf("col after move right = %d, want 1", app.kanban.col)
	}
	got, _ := db.Task(ctx, tasks[0].ID)
	if got.Status != model.StatusInProgress {
		t.Fatalf("status after ] = %s, want in_progress", got.Status)
	}
	if len(startedIDs) != 1 || startedIDs[0] != tasks[0].ID {
		t.Fatalf("queued agent not started when moving to in_progress: started=%v", startedIDs)
	}

	// Press [ to move back to To do: active agent and timer stop cleanly.
	app, cmd = appUpdate(t, app, keyPress("[", '['))
	app = flushCmd(t, app, cmd)
	got, _ = db.Task(ctx, tasks[0].ID)
	if got.Status != model.StatusTodo || got.Running() != nil {
		t.Fatalf("after [ status=%s running=%v, want todo & stopped", got.Status, got.Running())
	}
	if len(stoppedIDs) != 1 || stoppedIDs[0] != tasks[0].ID {
		t.Fatalf("active agent not stopped when moving to todo: stopped=%v", stoppedIDs)
	}

	// Undo restores the previous status (in_progress).
	app, cmd = appUpdate(t, app, keyPress("u", 'u'))
	app = flushCmd(t, app, cmd)
	got, _ = db.Task(ctx, tasks[0].ID)
	if got.Status != model.StatusInProgress {
		t.Fatalf("after undo status = %s, want in_progress", got.Status)
	}
}

func TestKanbanFiltersDetailAndAddInColumn(t *testing.T) {
	app, db, tasks, _, _ := kanbanTestApp(t)
	ctx := context.Background()

	app, cmd := appUpdate(t, app, keyPress("K", 'K'))
	app = flushCmd(t, app, cmd)

	// Project filter (P) cycles All -> Inbox -> Work -> All.
	app, cmd = appUpdate(t, app, keyPress("P", 'P'))
	app = flushCmd(t, app, cmd)
	if app.kanban.projectID == 0 || len(app.tasks) != 1 {
		t.Fatalf("after P filter: projectID=%d tasks=%d, want 1 task in Inbox", app.kanban.projectID, len(app.tasks))
	}

	// Clear filters (c) restores all 3 tasks.
	app, cmd = appUpdate(t, app, keyPress("c", 'c'))
	app = flushCmd(t, app, cmd)
	if app.kanban.projectID != 0 || len(app.tasks) != 3 {
		t.Fatalf("after c clear: projectID=%d tasks=%d", app.kanban.projectID, len(app.tasks))
	}

	// Priority filter (F) -> High only shows Write board specs.
	app = applyUpdate(t, app, keyPress("F", 'F'))
	cols := app.kanbanColumns(time.Now())
	if len(cols[0]) != 1 || len(cols[1]) != 0 || len(cols[2]) != 0 {
		t.Fatalf("priority High filter cols = [%d,%d,%d], want [1,0,0]", len(cols[0]), len(cols[1]), len(cols[2]))
	}
	app, cmd = appUpdate(t, app, keyPress("c", 'c'))
	app = flushCmd(t, app, cmd)

	// Due filter (D) -> Overdue only shows Write board specs.
	app = applyUpdate(t, app, keyPress("D", 'D'))
	cols = app.kanbanColumns(time.Now())
	if len(cols[0]) != 1 || len(cols[1]) != 0 || len(cols[2]) != 0 {
		t.Fatalf("due Overdue filter cols = [%d,%d,%d], want [1,0,0]", len(cols[0]), len(cols[1]), len(cols[2]))
	}
	app, cmd = appUpdate(t, app, keyPress("c", 'c'))
	app = flushCmd(t, app, cmd)

	// Navigate right to In progress column and open TaskDetail with Enter.
	app = applyUpdate(t, app, keyPress("l", 'l'))
	if app.kanban.col != 1 {
		t.Fatalf("col after l = %d, want 1", app.kanban.col)
	}
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	app = flushCmd(t, app, cmd)
	if !app.taskDetail.open || app.taskDetail.taskID != tasks[1].ID {
		t.Fatalf("enter on Kanban card did not open detail for %d: open=%v id=%d", tasks[1].ID, app.taskDetail.open, app.taskDetail.taskID)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "Back to Kanban") {
		t.Fatal("Task detail opened from Kanban missing 'Back to Kanban'")
	}
	// Esc returns to Kanban (still open!).
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEscape))
	app = flushCmd(t, app, cmd)
	if app.taskDetail.open || !app.kanban.open {
		t.Fatalf("esc from TaskDetail did not return to Kanban: detail=%v kanban=%v", app.taskDetail.open, app.kanban.open)
	}

	// Pressing a while in In progress column creates a task with StatusInProgress.
	app = applyUpdate(t, app, keyPress("a", 'a'))
	if app.screen != screenForm {
		t.Fatalf("screen = %v, want screenForm", app.screen)
	}
	app.form.title.SetValue("New active card")
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = flushCmd(t, app, cmd)
	all, err := db.Tasks(ctx, store.TaskFilter{View: store.ViewAll})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, tk := range all {
		if tk.Title == "New active card" && tk.Status == model.StatusInProgress {
			found = true
		}
	}
	if !found {
		t.Fatalf("task added from In progress column did not get in_progress status: %+v", all)
	}
}

func TestKanbanFitsAllTerminalSizes(t *testing.T) {
	app, _, _, _, _ := kanbanTestApp(t)
	app, cmd := appUpdate(t, app, keyPress("K", 'K'))
	app = flushCmd(t, app, cmd)

	for _, size := range [][2]int{{60, 16}, {72, 22}, {80, 24}, {100, 30}, {120, 34}, {180, 45}} {
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := app.View().Content
		lines := strings.Split(view, "\n")
		if len(lines) != size[1] {
			t.Fatalf("at %v got %d lines, want %d", size, len(lines), size[1])
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w != size[0] {
				t.Fatalf("at %v line %d is %d wide, want %d:\n%s", size, i, w, size[0], ansi.Strip(line))
			}
		}
		plain := ansi.Strip(view)
		if !strings.Contains(plain, "Kanban board") || !strings.Contains(plain, "TO DO") {
			t.Fatalf("at %v missing Kanban header/columns:\n%s", size, plain)
		}
	}
}

func TestKanbanSearchTagSortAndMouse(t *testing.T) {
	app, _, tasks, _, _ := kanbanTestApp(t)
	app, cmd := appUpdate(t, app, keyPress("K", 'K'))
	app = flushCmd(t, app, cmd)

	// Search filter: typing 'q' while filtering must NOT quit.
	app = applyUpdate(t, app, keyPress("/", '/'))
	if !app.kanban.filtering {
		t.Fatal("/ did not start Kanban search filter")
	}
	app, cmd = appUpdate(t, app, keyPress("q", 'q'))
	if cmd != nil {
		for _, m := range runCommand(t, cmd) {
			if _, isQuit := m.(tea.QuitMsg); isQuit {
				t.Fatal("typing q in Kanban search quit the app")
			}
		}
	}
	// Escape clears search filter without closing Kanban.
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEscape))
	app = flushCmd(t, app, cmd)
	if !app.kanban.open || app.kanban.filtering || app.kanban.query != "" {
		t.Fatalf("esc from search: open=%v filtering=%v query=%q", app.kanban.open, app.kanban.filtering, app.kanban.query)
	}

	// Sort cycling (o).
	app, cmd = appUpdate(t, app, keyPress("o", 'o'))
	app = flushCmd(t, app, cmd)
	if app.kanban.sort != store.SortPriority {
		t.Fatalf("sort after o = %s, want priority", app.kanban.sort)
	}

	// Clicking a card in column 1 selects it; clicking it again opens TaskDetail.
	colWidths, _, _ := app.kanbanGeometry()
	col1X := app.horizontalMargin() + colWidths[0] + 1 + 4
	cardY := app.verticalMargin() + 2 + 3 // header(1) + filter(1) + border(1) + colHead(2)
	app, cmd = appUpdate(t, app, tea.MouseClickMsg{X: col1X, Y: cardY, Button: tea.MouseLeft})
	app = flushCmd(t, app, cmd)
	if app.kanban.col != 1 || app.taskDetail.open {
		t.Fatalf("first click on col 1 card: col=%d detailOpen=%v", app.kanban.col, app.taskDetail.open)
	}
	app, cmd = appUpdate(t, app, tea.MouseClickMsg{X: col1X, Y: cardY, Button: tea.MouseLeft})
	app = flushCmd(t, app, cmd)
	if !app.taskDetail.open || app.taskDetail.taskID != tasks[1].ID {
		t.Fatalf("second click on selected card did not open detail: open=%v id=%d", app.taskDetail.open, app.taskDetail.taskID)
	}

	// Esc back to Kanban, then click "← Home" in header to close Kanban.
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEscape))
	app = flushCmd(t, app, cmd)
	app, cmd = appUpdate(t, app, tea.MouseClickMsg{X: app.horizontalMargin() + 12, Y: app.verticalMargin(), Button: tea.MouseLeft})
	app = flushCmd(t, app, cmd)
	if app.kanban.open {
		t.Fatal("clicking ← Home in Kanban header did not close Kanban")
	}
}
