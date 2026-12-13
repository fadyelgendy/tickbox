//go:build !windows

package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func (f fixture) addTask(t *testing.T, projectID int64, title string) model.Task {
	t.Helper()
	task := model.Task{ProjectID: projectID, Title: title, Status: model.StatusInProgress}
	if err := f.db.CreateTask(context.Background(), &task, nil); err != nil {
		t.Fatal(err)
	}
	got, err := f.db.Task(context.Background(), task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f fixture) newRunFor(t *testing.T, taskID int64, kind string) model.AgentRun {
	t.Helper()
	run, err := f.db.StartAgentRun(context.Background(), taskID, kind, func(id int64) string {
		return logPath(f.dbPath, id)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(run.LogPath), 0o755); err != nil {
		t.Fatal(err)
	}
	return run
}

// By default (separate session), each task in a project executes in its own
// brand-new Claude session so context never leaks between tasks.
func TestSeparateSessionDefaultClaude(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()

	run1 := f.newRun(t, "claude")
	if err := Run(ctx, f.db, f.dbPath, run1.ID); err != nil {
		t.Fatal(err)
	}
	got1, log1 := f.finished(t, run1.ID)
	if got1.SessionID == "" {
		t.Fatal("first run recorded no session ID")
	}
	if !strings.Contains(log1, "separate session (default)") {
		t.Errorf("first log missing separate session note:\n%s", log1)
	}

	task2 := f.addTask(t, f.task.ProjectID, "Refactor billing")
	run2 := f.newRunFor(t, task2.ID, "claude")
	if err := Run(ctx, f.db, f.dbPath, run2.ID); err != nil {
		t.Fatal(err)
	}
	got2, log2 := f.finished(t, run2.ID)
	if got2.SessionID == "" || got2.SessionID == got1.SessionID {
		t.Fatalf("second run reused session ID: first=%q second=%q", got1.SessionID, got2.SessionID)
	}
	args, _ := os.ReadFile(out)
	if strings.Contains(string(args), "--resume") {
		t.Fatalf("separate session passed --resume:\n%s", args)
	}
	if !strings.Contains(string(args), "--session-id\n"+got2.SessionID) {
		t.Fatalf("second run missing its own --session-id:\n%s", args)
	}
	if !strings.Contains(log2, "separate session (default)") {
		t.Errorf("second log missing separate session note:\n%s", log2)
	}
}

// By default (separate session), each Codex task starts a fresh session
// without resuming an earlier task's session.
func TestSeparateSessionDefaultCodex(t *testing.T) {
	f := newFixture(t, map[string]string{"codex": `
printf '%s\n' "$@" > "$TICKBOX_TEST_OUT"
n=$(cat "$TICKBOX_TEST_COUNT" 2>/dev/null || echo 0)
n=$((n + 1))
echo "$n" > "$TICKBOX_TEST_COUNT"
echo "session id: 0199-codex-$n" >&2
`})
	tmp := t.TempDir()
	out := filepath.Join(tmp, "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	t.Setenv("TICKBOX_TEST_COUNT", filepath.Join(tmp, "count"))
	ctx := context.Background()

	run1 := f.newRun(t, "codex")
	if err := Run(ctx, f.db, f.dbPath, run1.ID); err != nil {
		t.Fatal(err)
	}
	got1, _ := f.finished(t, run1.ID)

	task2 := f.addTask(t, f.task.ProjectID, "Add metrics")
	run2 := f.newRunFor(t, task2.ID, "codex")
	if err := Run(ctx, f.db, f.dbPath, run2.ID); err != nil {
		t.Fatal(err)
	}
	got2, log2 := f.finished(t, run2.ID)
	if got1.SessionID != "0199-codex-1" || got2.SessionID != "0199-codex-2" {
		t.Fatalf("sessions = %q, %q; want distinct sessions", got1.SessionID, got2.SessionID)
	}
	args, _ := os.ReadFile(out)
	if strings.Contains(string(args), "\nresume\n") {
		t.Fatalf("separate codex session resumed an earlier task:\n%s", args)
	}
	if !strings.Contains(log2, "separate session (default)") {
		t.Errorf("second codex log missing separate session note:\n%s", log2)
	}
}

// In same-session mode, a subsequent task in the same project reuses the
// project's latest Claude session with a shared-session prompt, and switching
// back to separate session isolates later tasks again.
func TestSameSessionReusesClaudeSessionAndSwitchesBack(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()

	if _, err := f.db.UpdateProjectSettings(ctx, f.task.ProjectID, f.source, "Never push to main.", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}

	// First task in the project starts a brand new shared session.
	run1 := f.newRun(t, "claude")
	if err := Run(ctx, f.db, f.dbPath, run1.ID); err != nil {
		t.Fatal(err)
	}
	got1, log1 := f.finished(t, run1.ID)
	if !strings.Contains(log1, "starting a new shared project session") {
		t.Errorf("first same-session log:\n%s", log1)
	}

	// Second task reuses run1's session ID.
	task2 := f.addTask(t, f.task.ProjectID, "Add logout button")
	run2 := f.newRunFor(t, task2.ID, "claude")
	if err := Run(ctx, f.db, f.dbPath, run2.ID); err != nil {
		t.Fatal(err)
	}
	got2, log2 := f.finished(t, run2.ID)
	if got2.SessionID != got1.SessionID {
		t.Fatalf("second run session = %q, want reused %q", got2.SessionID, got1.SessionID)
	}
	if !strings.Contains(log2, "continuing project session "+got1.SessionID) {
		t.Errorf("second log doesn't note shared session:\n%s", log2)
	}
	args, _ := os.ReadFile(out)
	for _, want := range []string{"--resume\n" + got1.SessionID, "shared agent session on a new task", "Add logout button"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("shared-session claude args missing %q:\n%s", want, args)
		}
	}
	if strings.Contains(string(args), "--session-id") {
		t.Errorf("shared-session run shouldn't pass --session-id:\n%s", args)
	}
	if strings.Contains(string(args), "NOT from the beginning") {
		t.Errorf("shared-session run used ResumePrompt instead of SharedSessionPrompt:\n%s", args)
	}

	// Switching the project back to separate session isolates the next task.
	if _, err := f.db.UpdateProjectSettings(ctx, f.task.ProjectID, f.source, "Never push to main.", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task3 := f.addTask(t, f.task.ProjectID, "Separate task")
	run3 := f.newRunFor(t, task3.ID, "claude")
	if err := Run(ctx, f.db, f.dbPath, run3.ID); err != nil {
		t.Fatal(err)
	}
	got3, _ := f.finished(t, run3.ID)
	if got3.SessionID == "" || got3.SessionID == got1.SessionID {
		t.Fatalf("after switching to separate, got session %q (same as %q)", got3.SessionID, got1.SessionID)
	}
}

// In same-session mode, Codex reuses the project's previous Codex session via
// `codex exec ... resume <id>`.
func TestSameSessionReusesCodexSession(t *testing.T) {
	f := newFixture(t, map[string]string{"codex": `
printf '%s\n' "$@" > "$TICKBOX_TEST_OUT"
echo 'session id: 0199-shared-codex' >&2
`})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()

	if _, err := f.db.UpdateProjectSettings(ctx, f.task.ProjectID, f.source, "", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}
	run1 := f.newRun(t, "codex")
	if err := Run(ctx, f.db, f.dbPath, run1.ID); err != nil {
		t.Fatal(err)
	}
	task2 := f.addTask(t, f.task.ProjectID, "Follow-up fix")
	run2 := f.newRunFor(t, task2.ID, "codex")
	if err := Run(ctx, f.db, f.dbPath, run2.ID); err != nil {
		t.Fatal(err)
	}
	got2, log2 := f.finished(t, run2.ID)
	if got2.SessionID != "0199-shared-codex" {
		t.Fatalf("second codex run session = %q", got2.SessionID)
	}
	args, _ := os.ReadFile(out)
	if !strings.Contains(string(args), "\nresume\n0199-shared-codex\nYou are continuing in this project's shared agent session") {
		t.Fatalf("second codex run didn't reuse shared session:\n%s", args)
	}
	if !strings.Contains(log2, "continuing project session 0199-shared-codex") {
		t.Errorf("second codex log missing shared session note:\n%s", log2)
	}
}

// When same-session is set but another run for the same agent is already
// active in the project, the new run safely starts a separate session rather
// than racing on the in-flight session file.
func TestSameSessionActiveConflictFallsBackToSeparate(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()

	if _, err := f.db.UpdateProjectSettings(ctx, f.task.ProjectID, f.source, "", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}
	// Simulate an already-active run on task 1.
	active := f.newRun(t, "claude")
	if err := f.db.SetAgentRunSession(ctx, active.ID, "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"); err != nil {
		t.Fatal(err)
	}
	if err := f.db.MarkAgentRunRunning(ctx, active.ID, os.Getpid()); err != nil {
		t.Fatal(err)
	}

	task2 := f.addTask(t, f.task.ProjectID, "Concurrent task")
	run2 := f.newRunFor(t, task2.ID, "claude")
	if err := Run(ctx, f.db, f.dbPath, run2.ID); err != nil {
		t.Fatal(err)
	}
	got2, log2 := f.finished(t, run2.ID)
	if got2.SessionID == "" || got2.SessionID == "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee" {
		t.Fatalf("concurrent run reused active session: %q", got2.SessionID)
	}
	if !strings.Contains(log2, "starting a separate session to avoid conflict") {
		t.Errorf("log missing conflict fallback note:\n%s", log2)
	}
	args, _ := os.ReadFile(out)
	if strings.Contains(string(args), "--resume") {
		t.Fatalf("concurrent run passed --resume:\n%s", args)
	}
}
