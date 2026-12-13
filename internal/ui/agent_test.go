package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// stubAgents replaces the agent hooks: Claude counts as installed, Codex
// doesn't, and starting records a run without launching anything.
func stubAgents(t *testing.T, logDir string) (started *[]string, stopped *int) {
	t.Helper()
	started, stopped = new([]string), new(int)
	oldStart, oldStop, oldInstalled := startAgentRun, stopAgentRun, agentInstalled
	agentInstalled = func(k agent.Kind) bool { return k.ID == "claude" }
	startAgentRun = func(ctx context.Context, db *store.Store, dbPath string, taskID int64, kind string) (model.AgentRun, error) {
		*started = append(*started, kind)
		run, err := db.StartAgentRun(ctx, taskID, kind, func(id int64) string { return filepath.Join(logDir, "run.log") })
		if err != nil {
			return run, err
		}
		return run, db.MarkAgentRunRunning(ctx, run.ID, os.Getpid())
	}
	stopAgentRun = func(ctx context.Context, db *store.Store, run model.AgentRun) error {
		*stopped++
		return db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped by you.", nil)
	}
	t.Cleanup(func() { startAgentRun, stopAgentRun, agentInstalled = oldStart, oldStop, oldInstalled })
	return started, stopped
}

// runCmds applies what cmd produces, then reloads the snapshot the way the
// follow-up commands (skipped here, as they include slow toast timers) would.
func runCmds(t *testing.T, app App, cmd tea.Cmd) App {
	t.Helper()
	for _, msg := range runBatch(t, cmd) {
		if msg != nil {
			app = applyUpdate(t, app, msg)
		}
	}
	return settle(t, app)
}

func TestAssignAgentFlow(t *testing.T) {
	app, db := newTestApp(t)
	logDir := t.TempDir()
	started, stopped := stubAgents(t, logDir)
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "Fix login", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	// Without a source location the dialog doesn't open.
	app = applyUpdate(t, app, keyPress("A", 'A'))
	if app.agentDialog.open || !strings.Contains(app.errorText, "source location") {
		t.Fatalf("no source: open=%v err=%q", app.agentDialog.open, app.errorText)
	}
	if _, err := db.UpdateProjectSettings(ctx, 1, t.TempDir(), "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)

	app = applyUpdate(t, app, keyPress("A", 'A'))
	if !app.agentDialog.open {
		t.Fatal("A did not open the agent dialog")
	}
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "Assign an agent") || !strings.Contains(view, "Claude Code") || !strings.Contains(view, "not installed") || !strings.Contains(view, "Separate session (default)") {
		t.Fatalf("dialog view:\n%s", view)
	}
	// Codex isn't installed: choosing it is refused.
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if !app.agentDialog.open || len(*started) != 0 {
		t.Fatal("an uninstalled agent was started")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyUp))
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	app = runCmds(t, app, cmd)
	// The task isn't started, so the agent is queued rather than started.
	if len(*started) != 0 || app.agentDialog.open || app.selectedTask().PendingAgent != "claude" {
		t.Fatalf("started = %v, dialog open = %v, pending = %q", *started, app.agentDialog.open, app.selectedTask().PendingAgent)
	}
	if !strings.Contains(app.toast, "Claude Code will start") {
		t.Fatalf("toast = %q", app.toast)
	}
	view = ansi.Strip(app.View().Content)
	if !strings.Contains(view, "◇ Fix login") || !strings.Contains(view, "◇ Queued") {
		t.Fatalf("queued badge or detail missing:\n%s", view)
	}
	// A queued agent can be unassigned from the dialog.
	app = applyUpdate(t, app, keyPress("A", 'A'))
	last := app.agentDialog.options[len(app.agentDialog.options)-1]
	if !last.unassign || app.agentDialog.options[0].meta != "queued" {
		t.Fatalf("options while queued = %+v", app.agentDialog.options)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))

	// Starting the task hands it to the agent.
	app, cmd = appUpdate(t, app, keyPress("s", 's'))
	app = runCmds(t, app, cmd)
	if len(*started) != 1 || (*started)[0] != "claude" {
		t.Fatalf("started = %v", *started)
	}
	if !strings.Contains(app.toast, "Claude Code is working on it") {
		t.Fatalf("toast = %q", app.toast)
	}
	if !strings.Contains(app.toast, "separate session") {
		t.Fatalf("toast didn't notify separate session default: %q", app.toast)
	}
	selected := app.selectedTask()
	if selected.AgentRun == nil || selected.AgentRun.Status != model.AgentRunning || selected.Status != model.StatusInProgress || selected.PendingAgent != "" {
		t.Fatalf("task after start = %+v", selected)
	}
	view = ansi.Strip(app.View().Content)
	if !strings.Contains(view, "⟳ Fix login") || !strings.Contains(view, "⟳ Working") {
		t.Fatalf("list badge or detail status missing:\n%s", view)
	}

	// The log viewer shows the run's log and follows it.
	if err := os.WriteFile(selected.AgentRun.LogPath, []byte("tickbox: starting Claude Code\n→ Bash go test ./...\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, cmd = appUpdate(t, app, keyPress("L", 'L'))
	app = runCmds(t, app, cmd)
	if !app.logView.open || !strings.Contains(ansi.Strip(app.View().Content), "→ Bash go test ./...") {
		t.Fatalf("log viewer:\n%s", ansi.Strip(app.View().Content))
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.logView.open {
		t.Fatal("esc did not close the log viewer")
	}

	// A on a working task offers to stop it.
	app = applyUpdate(t, app, keyPress("A", 'A'))
	if len(app.agentDialog.options) != 1 || !strings.HasPrefix(app.agentDialog.options[0].label, "Stop") {
		t.Fatalf("options while running = %+v", app.agentDialog.options)
	}
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	app = runCmds(t, app, cmd)
	if *stopped != 1 || app.selectedTask().AgentRun.Status != model.AgentCancelled {
		t.Fatalf("stopped = %d, run = %+v", *stopped, app.selectedTask().AgentRun)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "■ Stopped") {
		t.Fatal("detail pane does not show the stopped run")
	}

	// A finished run marks the task for review in the list.
	run, err := db.StartAgentRun(ctx, task.ID, "claude", func(int64) string { return filepath.Join(logDir, "run2.log") })
	if err != nil {
		t.Fatal(err)
	}
	if err := db.FinishAgentRun(ctx, run.ID, model.AgentNeedsReview, "Fixed the refresh race.", "", nil); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	view = ansi.Strip(app.View().Content)
	if !strings.Contains(view, "◆ Fix login") || !strings.Contains(view, "Ready for review") || !strings.Contains(view, "Fixed the refresh race.") {
		t.Fatalf("review state missing:\n%s", view)
	}

	// Done tasks can't get an agent, and their badge goes away.
	if err := db.SetStatus(ctx, task.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	app = settle(t, app)
	app = applyUpdate(t, app, keyPress("A", 'A'))
	if app.agentDialog.open || !strings.Contains(app.errorText, "done") {
		t.Fatal("agent dialog opened on a done task")
	}
	if strings.Contains(ansi.Strip(app.View().Content), "◆ Fix login") {
		t.Fatal("done task still shows the review badge")
	}
}

func TestReadTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte("first line\nsecond line\nthird line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := agent.ReadLogTail(path, 15)
	if err != nil || got != "…\nthird line\n" {
		t.Fatalf("ReadLogTail = %q, %v", got, err)
	}
	if got, _ := agent.ReadLogTail(path, 1000); !strings.HasPrefix(got, "first line") {
		t.Fatalf("whole file = %q", got)
	}
}

func TestTaskKeysExplainEmptyList(t *testing.T) {
	app, _ := newTestApp(t) // Inbox, no tasks
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	for _, k := range []string{"e", "x", " ", "d", "p", "m", "s", "A", "L"} {
		app.errorText = ""
		app = applyUpdate(t, app, keyPress(k, rune(k[0])))
		if !strings.Contains(app.errorText, "No task selected") {
			t.Errorf("%q on an empty list: errorText = %q", k, app.errorText)
		}
		if app.screen == screenForm || app.picker.open || app.agentDialog.open || app.logView.open || app.confirmText != "" {
			t.Fatalf("%q on an empty list opened something", k)
		}
	}
	// In the sidebar, e and d still act on the project.
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app.errorText = ""
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if !app.settings.open {
		t.Fatal("e in the sidebar didn't open agent settings")
	}
}
