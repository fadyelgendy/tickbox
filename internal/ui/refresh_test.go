package ui

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// pollOnce runs one data-version check and any reload it starts, returning
// whether a reload happened.
func pollOnce(t *testing.T, app App) (App, bool) {
	t.Helper()
	app, cmd := appUpdate(t, app, checkDataVersion()())
	reloaded := false
	for _, msg := range runBatch(t, cmd) {
		if _, ok := msg.(snapshotMsg); ok {
			reloaded = true
			app = applyUpdate(t, app, msg)
		}
	}
	return app, reloaded
}

// runBatch runs a command, expanding batches.
func runBatch(t *testing.T, cmd tea.Cmd) []tea.Msg {
	t.Helper()
	if cmd == nil {
		return nil
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		out = append(out, runBatch(t, c)...)
	}
	return out
}

func TestAutoRefreshPicksUpOtherProcesses(t *testing.T) {
	interval := refreshInterval
	refreshInterval = time.Millisecond
	t.Cleanup(func() { refreshInterval = interval })
	path := filepath.Join(t.TempDir(), "tickbox.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	addInbox(t, db)
	agent, err := store.Open(path) // a second connection, like `tickbox mcp`
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = agent.Close() })
	ctx := context.Background()

	for _, title := range []string{"B task", "C task"} {
		task := model.Task{ProjectID: 1, Title: title, Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, nil); err != nil {
			t.Fatal(err)
		}
	}
	app := New(db, path)
	app.project = 0
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app.sort = store.SortTitle
	app = settle(t, app)
	app.selected = 1 // "C task"

	// The first check only records the version.
	app, reloaded := pollOnce(t, app)
	if reloaded {
		t.Fatal("first check reloaded")
	}

	// Our own writes don't trigger a reload.
	own := model.Task{ProjectID: 1, Title: "Z own task", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &own, nil); err != nil {
		t.Fatal(err)
	}
	if app, reloaded = pollOnce(t, app); reloaded {
		t.Fatal("own write triggered a reload")
	}

	// An agent's write is picked up, and the selection stays on "C task"
	// even though a task sorts in above it.
	added := model.Task{ProjectID: 1, Title: "A agent task", Status: model.StatusTodo}
	if err := agent.CreateTask(ctx, &added, nil); err != nil {
		t.Fatal(err)
	}
	app, reloaded = pollOnce(t, app)
	if !reloaded || len(app.tasks) != 4 {
		t.Fatalf("agent write: reloaded=%v tasks=%d, want reload with 4", reloaded, len(app.tasks))
	}
	if got := app.selectedTask().Title; got != "C task" {
		t.Fatalf("selected %q after refresh, want C task", got)
	}

	// While the task form is open the refresh waits, then happens once it
	// closes.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if err := agent.AppendNote(ctx, added.ID, "done by agent"); err != nil {
		t.Fatal(err)
	}
	if app, reloaded = pollOnce(t, app); reloaded {
		t.Fatal("reloaded under the open form")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.screen == screenForm {
		t.Fatal("form did not close")
	}
	if _, reloaded = pollOnce(t, app); !reloaded {
		t.Fatal("deferred refresh did not happen after the form closed")
	}
}
