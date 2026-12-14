//go:build !windows

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// TestMain lets the test binary act as `tickbox agent-run`, so Start can
// launch a real detached runner.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "agent-run" {
		flags := flag.NewFlagSet("agent-run", flag.ExitOnError)
		dbPath := flags.String("db", "", "")
		_ = flags.Parse(os.Args[2:])
		id, _ := strconv.ParseInt(flags.Arg(0), 10, 64)
		db, err := store.Open(*dbPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		err = Run(context.Background(), db, *dbPath, id)
		_ = db.Close()
		if err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type fixture struct {
	db     *store.Store
	dbPath string
	task   model.Task
	source string
}

// newFixture makes a database with one task in a project whose source
// folder exists, and puts fake agent scripts first on PATH.
func newFixture(t *testing.T, scripts map[string]string) fixture {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Only the fake agents and system tools, so real installs don't leak in.
	t.Setenv("PATH", strings.Join([]string{bin, "/usr/bin", "/bin"}, string(os.PathListSeparator)))

	dbPath := filepath.Join(dir, "tickbox.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	project, err := db.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "src")
	if err := os.Mkdir(source, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := db.UpdateProjectSettings(ctx, project.ID, source, "Never push to main.", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: project.ID, Title: "Fix login", Notes: "Token refresh fails.", Status: model.StatusTodo,
		Subtasks: []model.Subtask{{Title: "reproduce"}}}
	if err := db.CreateTask(ctx, &task, []string{"backend"}); err != nil {
		t.Fatal(err)
	}
	if task, err = db.Task(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	return fixture{db: db, dbPath: dbPath, task: task, source: source}
}

// newRun records a run without launching a runner, for driving Run directly.
func (f fixture) newRun(t *testing.T, kind string) model.AgentRun {
	t.Helper()
	run, err := f.db.StartAgentRun(context.Background(), f.task.ID, kind, func(id int64) string {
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

func (f fixture) finished(t *testing.T, id int64) (model.AgentRun, string) {
	t.Helper()
	run, err := f.db.AgentRun(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(run.LogPath)
	return run, string(log)
}

const claudeSuccess = `
pwd > "$TICKBOX_TEST_OUT"
printf '%s\n' "$@" >> "$TICKBOX_TEST_OUT"
echo '{"type":"system","subtype":"init","model":"test-model"}'
echo '{"type":"assistant","message":{"content":[{"type":"text","text":"Looking at auth.go"},{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}'
echo '{"type":"user","message":{"content":[{"type":"tool_result","is_error":true,"content":"FAIL auth_test.go"}]}}'
echo 'not json at all'
echo '{"type":"result","subtype":"success","is_error":false,"result":"Fixed the refresh race.","num_turns":3,"total_cost_usd":0.12,"duration_ms":61000}'
`

func TestRunClaudeSuccess(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	run := f.newRun(t, "claude")

	if err := Run(context.Background(), f.db, f.dbPath, run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	got, log := f.finished(t, run.ID)
	if got.Status != model.AgentNeedsReview || got.Summary != "Fixed the refresh race." || got.ExitCode == nil || *got.ExitCode != 0 || got.EndedAt == nil {
		t.Fatalf("run = %+v", got)
	}
	for _, want := range []string{"model test-model", "Looking at auth.go", "→ Bash go test ./...", "✗ FAIL auth_test.go", "not json at all", "1m1s, 3 turns, $0.12", "ready for review", "permissions: full access", "session: separate session (default)"} {
		if !strings.Contains(log, want) {
			t.Errorf("log is missing %q:\n%s", want, log)
		}
	}
	task, _ := f.db.Task(context.Background(), f.task.ID)
	if task.Status != model.StatusInProgress {
		t.Errorf("task status = %s, want in_progress", task.Status)
	}

	invocation, _ := os.ReadFile(out)
	lines := strings.Split(string(invocation), "\n")
	if resolved, _ := filepath.EvalSymlinks(f.source); lines[0] != f.source && lines[0] != resolved {
		t.Errorf("agent ran in %q, want %q", lines[0], f.source)
	}
	args := string(invocation)
	for _, want := range []string{"--permission-mode\nbypassPermissions", "--output-format\nstream-json", "Never push to main.", "Task #", "] " + strconv.FormatInt(f.task.Subtasks[0].ID, 10) + ": reproduce", `"--db","` + f.dbPath} {
		if !strings.Contains(args, want) {
			t.Errorf("claude arguments are missing %q", want)
		}
	}
}

func TestRunFailures(t *testing.T) {
	f := newFixture(t, map[string]string{
		"claude": `echo '{"type":"result","subtype":"error_max_turns","is_error":true,"result":"ran out"}'`,
		"codex":  "echo 'boom' >&2\nexit 3",
	})
	run := f.newRun(t, "codex")
	_ = Run(context.Background(), f.db, f.dbPath, run.ID)
	got, log := f.finished(t, run.ID)
	if got.Status != model.AgentFailed || got.ExitCode == nil || *got.ExitCode != 3 || !strings.Contains(log, "boom") {
		t.Fatalf("exit 3: run = %+v\nlog:\n%s", got, log)
	}

	run = f.newRun(t, "claude")
	_ = Run(context.Background(), f.db, f.dbPath, run.ID)
	if got, _ := f.finished(t, run.ID); got.Status != model.AgentFailed || got.Summary != "ran out" {
		t.Fatalf("error result: run = %+v", got)
	}

	// A source folder that has gone missing fails cleanly.
	run = f.newRun(t, "claude")
	if err := os.Remove(f.source); err != nil {
		t.Fatal(err)
	}
	_ = Run(context.Background(), f.db, f.dbPath, run.ID)
	if got, _ := f.finished(t, run.ID); got.Status != model.AgentFailed || !strings.Contains(got.Error, "not a folder") {
		t.Fatalf("missing folder: run = %+v", got)
	}
}

func TestRunCodexSummary(t *testing.T) {
	f := newFixture(t, map[string]string{"codex": `
while [ $# -gt 0 ]; do
  case "$1" in
    -o) shift; echo "Codex summary" > "$1" ;;
    -C) shift; echo "cd $1" ;;
    --sandbox) shift; echo "sandbox $1" ;;
  esac
  shift
done
`})
	run := f.newRun(t, "codex")
	if err := Run(context.Background(), f.db, f.dbPath, run.ID); err != nil {
		t.Fatal(err)
	}
	got, log := f.finished(t, run.ID)
	if got.Status != model.AgentNeedsReview || got.Summary != "Codex summary" {
		t.Fatalf("run = %+v", got)
	}
	if !strings.Contains(log, "cd "+f.source) || strings.Contains(log, "\nsandbox ") {
		t.Fatalf("codex arguments not as expected:\n%s", log)
	}
	if _, err := os.Stat(run.LogPath + ".summary"); !errors.Is(err, os.ErrNotExist) {
		t.Error("summary file was left behind")
	}
}

func TestStartStopAndBusyProject(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": "echo started\nexec sleep 30"})
	executable = func() (string, error) { return os.Args[0], nil }
	t.Cleanup(func() { executable = os.Executable })
	ctx := context.Background()

	run, err := Start(ctx, f.db, f.dbPath, f.task.ID, "claude")
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if run.PID == 0 {
		t.Fatal("Start() didn't record the runner's pid")
	}
	waitFor(t, func() bool {
		got, log := f.finished(t, run.ID)
		return got.Status == model.AgentRunning && strings.Contains(log, "started")
	})

	// A second agent on the same task is refused.
	if _, err := Start(ctx, f.db, f.dbPath, f.task.ID, "claude"); !errors.Is(err, store.ErrAgentBusy) {
		t.Fatalf("second Start() on the task error = %v, want ErrAgentBusy", err)
	}
	// Another task in the same project gets its own agent in parallel.
	other := model.Task{ProjectID: f.task.ProjectID, Title: "Other", Status: model.StatusTodo}
	if err := f.db.CreateTask(ctx, &other, nil); err != nil {
		t.Fatal(err)
	}
	parallel, err := Start(ctx, f.db, f.dbPath, other.ID, "claude")
	if err != nil {
		t.Fatalf("parallel Start() error = %v", err)
	}
	waitFor(t, func() bool {
		got, _ := f.finished(t, parallel.ID)
		return got.Status == model.AgentRunning
	})
	if latest, _ := f.db.AgentRun(ctx, parallel.ID); latest.Status.Active() {
		if err := Stop(ctx, f.db, latest); err != nil {
			t.Fatalf("Stop(parallel) error = %v", err)
		}
	}
	waitFor(t, func() bool { return !alive(parallel.PID) })

	current, _ := f.db.AgentRun(ctx, run.ID)
	if err := Stop(ctx, f.db, current); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if got, _ := f.finished(t, run.ID); got.Status != model.AgentCancelled {
		t.Fatalf("status after Stop = %s", got.Status)
	}
	waitFor(t, func() bool { return !alive(run.PID) })
	// Stopping again with the stale copy is harmless.
	if err := Stop(ctx, f.db, current); err != nil {
		t.Fatalf("second Stop() error = %v", err)
	}

	if _, err := Start(ctx, f.db, f.dbPath, f.task.ID, "nope"); err == nil {
		t.Fatal("unknown agent accepted")
	}
	lookPath = func(file string) (string, error) { return "", errors.New("not found") }
	t.Cleanup(func() { lookPath = exec.LookPath })
	if _, err := Start(ctx, f.db, f.dbPath, f.task.ID, "codex"); err == nil || !strings.Contains(err.Error(), "isn't installed") {
		t.Fatalf("missing codex error = %v", err)
	}
}

func TestReapStale(t *testing.T) {
	f := newFixture(t, nil)
	ctx := context.Background()
	run := f.newRun(t, "claude")
	// A pid that can't exist.
	if err := f.db.MarkAgentRunRunning(ctx, run.ID, 1<<22+12345); err != nil {
		t.Fatal(err)
	}
	reaped, err := ReapStale(ctx, f.db)
	if err != nil || reaped != 1 {
		t.Fatalf("ReapStale() = %d, %v", reaped, err)
	}
	if got, _ := f.finished(t, run.ID); got.Status != model.AgentFailed || !strings.Contains(got.Error, "ended unexpectedly") {
		t.Fatalf("run = %+v", got)
	}

	// A live runner is left alone.
	run = f.newRun(t, "claude")
	if err := f.db.MarkAgentRunRunning(ctx, run.ID, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if reaped, _ := ReapStale(ctx, f.db); reaped != 0 {
		t.Fatal("reaped a live run")
	}
}

func TestPromptAndArgs(t *testing.T) {
	due := time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC)
	task := model.Task{ID: 7, Title: "Ship it", Priority: model.PriorityHigh, DueAt: &due, Notes: "Carefully.",
		Tags: []model.Tag{{Name: "release"}}, Subtasks: []model.Subtask{{ID: 3, Title: "tag", Done: true}}}
	project := model.Project{Name: "Work", SourcePath: "/src/work", AgentRules: "Run make test."}
	prompt := Prompt(task, project)
	for _, want := range []string{"Task #7: Ship it", "Priority: high", "#release", "Carefully.", "- [x] 3: tag", "Run make test.", "/src/work", "task_id 7"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	if strings.Contains(Prompt(model.Task{ID: 1, Title: "x"}, model.Project{}), "Project rules") {
		t.Error("prompt mentions rules when there are none")
	}

	claude, _ := Lookup("claude")
	args := claude.args(invocation{prompt: "p", exe: "/bin/tickbox", dbPath: "/data/t.db"})
	var cfg struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	for i, arg := range args {
		if arg == "--mcp-config" {
			if err := json.Unmarshal([]byte(args[i+1]), &cfg); err != nil {
				t.Fatal(err)
			}
		}
	}
	if s := cfg.MCPServers["tickbox"]; s.Command != "/bin/tickbox" || strings.Join(s.Args, " ") != "mcp --db /data/t.db" {
		t.Fatalf("mcp config = %+v", cfg)
	}
	// Full access is the default; guarded uses the auto permission mode.
	if j := strings.Join(args, " "); !strings.Contains(j, "--permission-mode bypassPermissions") {
		t.Errorf("default claude args = %s, want bypassPermissions", j)
	}
	if j := strings.Join(claude.args(invocation{prompt: "p", access: model.AccessGuarded}), " "); !strings.Contains(j, "--permission-mode auto") || !strings.Contains(j, "--permission-prompt-tool mcp__tickbox__approve_action") {
		t.Errorf("guarded claude args = %s, want auto with tickbox answering permission prompts", j)
	}
	if strings.Contains(strings.Join(args, " "), "--permission-prompt-tool") {
		t.Error("full-access claude has no permission prompts to answer")
	}
	// In a run, the MCP server knows its task and run, so questions reach them.
	for i, arg := range claude.args(invocation{prompt: "p", exe: "/bin/tickbox", dbPath: "/data/t.db", taskID: 7, runID: 3}) {
		if arg == "--mcp-config" {
			if !strings.Contains(claude.args(invocation{taskID: 7, runID: 3, exe: "x", dbPath: "d"})[i+1], `"--task","7","--run","3"`) {
				t.Errorf("mcp config for a run doesn't name its task and run")
			}
		}
	}
	if !strings.Contains(prompt, "ask_user") {
		t.Error("prompt doesn't tell the agent how to ask the user")
	}
	codex, _ := Lookup("codex")
	joined := strings.Join(codex.args(invocation{prompt: "p", workdir: "/w", exe: `/bin/tick "box"`, dbPath: "/d.db", summaryPath: "/s"}), " ")
	if strings.Contains(joined, "--sandbox") || strings.Contains(joined, "--approve-for-me") {
		t.Error("full-access codex must not be sandboxed")
	}
	for _, want := range []string{"--dangerously-bypass-approvals-and-sandbox", "-C /w", "-o /s", `mcp_servers.tickbox.command="/bin/tick \"box\""`, `mcp_servers.tickbox.args=["mcp","--db","/d.db"]`, "mcp_servers.tickbox.tool_timeout_sec=86400"} {
		if !strings.Contains(joined, want) {
			t.Errorf("codex args missing %q in %s", want, joined)
		}
	}
	guarded := strings.Join(codex.args(invocation{prompt: "p", workdir: "/w", access: model.AccessGuarded}), " ")
	if !strings.Contains(guarded, "--approve-for-me") || strings.Contains(guarded, "--dangerously") || strings.Contains(guarded, "--sandbox") {
		t.Errorf("guarded codex args = %s", guarded)
	}
	if Name("codex") != "Codex" || Name("other") != "other" {
		t.Error("Name() is wrong")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting")
}

func TestPromptListsAttachments(t *testing.T) {
	task := model.Task{ID: 2, Title: "Read the spec", Attachments: []model.Attachment{
		{ID: 5, Name: "spec.pdf", Path: "/data/attachments/2/spec.pdf", Size: 2048, Mime: "application/pdf"},
	}}
	prompt := Prompt(task, model.Project{SourcePath: "/w"})
	for _, want := range []string{"Attached files", "5: spec.pdf", "/data/attachments/2/spec.pdf", "2.0 KB", "read_attachment"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt is missing %q", want)
		}
	}
	claude, _ := Lookup("claude")
	args := strings.Join(claude.args(invocation{prompt: "p", extraDirs: []string{"/data/attachments/2"}}), " ")
	if !strings.Contains(args, "--add-dir /data/attachments/2") {
		t.Errorf("claude args don't allow the attachments folder: %s", args)
	}
}

func TestKindsMetadataAndPath(t *testing.T) {
	if len(Kinds) == 0 {
		t.Fatal("Kinds is empty")
	}
	for _, k := range Kinds {
		if k.ID == "" || k.Name == "" || k.Binary == "" || k.Description == "" {
			t.Errorf("agent %+v is missing metadata", k)
		}
		if !strings.HasPrefix(k.InstallURL, "https://") {
			t.Errorf("agent %s install URL %q must use https", k.ID, k.InstallURL)
		}
	}
	old := lookPath
	t.Cleanup(func() { lookPath = old })
	lookPath = func(file string) (string, error) {
		if file == "claude" {
			return "/usr/local/bin/claude", nil
		}
		return "", errors.New("not found")
	}
	claude, _ := Lookup("claude")
	codex, _ := Lookup("codex")
	if !claude.Installed() || claude.Path() != "/usr/local/bin/claude" {
		t.Fatalf("claude Installed=%v Path=%q", claude.Installed(), claude.Path())
	}
	if codex.Installed() || codex.Path() != "" {
		t.Fatalf("codex Installed=%v Path=%q", codex.Installed(), codex.Path())
	}
}

func TestAgentSettingsAppliedToArgsPromptAndRun(t *testing.T) {
	claude, _ := Lookup("claude")
	codex, _ := Lookup("codex")
	cfg := model.AgentSettings{
		AgentID:      "claude",
		Enabled:      true,
		Model:        "opus",
		Effort:       "high",
		ExtraArgs:    `--max-budget-usd 5 --append-system-prompt "stay concise"`,
		Instructions: "Prefer small focused patches.",
	}

	claudeArgs := strings.Join(claude.args(invocation{prompt: "p", settings: cfg}), " ")
	for _, want := range []string{"--model opus", "--effort high", "--max-budget-usd 5", "--append-system-prompt stay concise"} {
		if !strings.Contains(claudeArgs, want) {
			t.Errorf("claude args missing %q: %s", want, claudeArgs)
		}
	}

	codexCfg := cfg
	codexCfg.AgentID = "codex"
	codexCfg.Model = "gpt-5.4"
	codexCfg.Effort = "max"
	codexCfg.ExtraArgs = `--profile work`
	codexArgs := strings.Join(codex.args(invocation{prompt: "p", workdir: "/w", settings: codexCfg}), " ")
	for _, want := range []string{"-m gpt-5.4", `model_reasoning_effort="xhigh"`, "--profile work"} {
		if !strings.Contains(codexArgs, want) {
			t.Errorf("codex args missing %q: %s", want, codexArgs)
		}
	}

	prompt := PromptFor(model.Task{ID: 1, Title: "Work"}, model.Project{Name: "P", SourcePath: "/w", AgentRules: "Run tests."}, cfg)
	if !strings.Contains(prompt, "Agent instructions:\nPrefer small focused patches.") {
		t.Errorf("prompt missing agent instructions:\n%s", prompt)
	}
	if strings.Index(prompt, "Agent instructions:") > strings.Index(prompt, "Project rules.") {
		t.Errorf("agent instructions should appear before project rules:\n%s", prompt)
	}

	// End-to-end run using a custom binary outside PATH and custom model/effort.
	f := newFixture(t, map[string]string{})
	customBin := filepath.Join(t.TempDir(), "my-claude")
	if err := os.WriteFile(customBin, []byte("#!/bin/sh\n"+claudeSuccess), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.UpdateAgentSettings(context.Background(), model.AgentSettings{
		AgentID:    "claude",
		Enabled:    true,
		BinaryPath: customBin,
		Model:      "sonnet",
		Effort:     "medium",
		ExtraArgs:  "--max-budget-usd 2",
	}); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	run := f.newRun(t, "claude")
	if err := Run(context.Background(), f.db, f.dbPath, run.ID); err != nil {
		t.Fatalf("Run() with custom binary error = %v", err)
	}
	got, log := f.finished(t, run.ID)
	if got.Status != model.AgentNeedsReview {
		t.Fatalf("status = %s, want needs_review; log:\n%s", got.Status, log)
	}
	for _, want := range []string{"configured model: sonnet", "reasoning effort: medium", "extra flags: --max-budget-usd 2"} {
		if !strings.Contains(log, want) {
			t.Errorf("log missing %q:\n%s", want, log)
		}
	}
	invOut, _ := os.ReadFile(out)
	if !strings.Contains(string(invOut), "--model\nsonnet\n") || !strings.Contains(string(invOut), "--effort\nmedium\n") {
		t.Errorf("custom binary did not receive model/effort flags:\n%s", string(invOut))
	}

	// Disabling the agent blocks assignment and start.
	if _, err := f.db.UpdateAgentSettings(context.Background(), model.AgentSettings{
		AgentID: "claude",
		Enabled: false,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := Assign(context.Background(), f.db, f.dbPath, f.task.ID, "claude", Start); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Assign() on disabled agent = %v, want disabled error", err)
	}
}
