package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// A fresh Claude run gets a session ID up front; once stopped, resuming it
// continues that session with a prompt to pick up where it left off.
func TestResumeClaudeContinuesSession(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()

	first := f.newRun(t, "claude")
	if err := Run(ctx, f.db, f.dbPath, first.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := f.finished(t, first.ID)
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(got.SessionID) {
		t.Fatalf("session ID = %q, want a UUID", got.SessionID)
	}
	if args, _ := os.ReadFile(out); !strings.Contains(string(args), "--session-id\n"+got.SessionID) {
		t.Fatalf("claude wasn't given its session ID:\n%s", args)
	}
	// Finished cleanly: nothing to resume.
	if got.CanResume() {
		t.Fatal("a run ready for review shouldn't be resumable")
	}
	if _, err := f.db.ResumeAgentRun(ctx, first.ID, func(int64) string { return "" }); !errors.Is(err, store.ErrNotResumable) {
		t.Fatalf("resume finished run: err = %v", err)
	}

	// Pretend it was stopped part way.
	stopped := f.newRun(t, "claude")
	if err := f.db.SetAgentRunSession(ctx, stopped.ID, "11111111-2222-4333-8444-555555555555"); err != nil {
		t.Fatal(err)
	}
	if err := f.db.FinishAgentRun(ctx, stopped.ID, model.AgentCancelled, "", "Stopped by you.", nil); err != nil {
		t.Fatal(err)
	}
	if prev, _ := f.db.AgentRun(ctx, stopped.ID); !prev.Resumable {
		t.Fatalf("stopped run not resumable: %+v", prev)
	}
	resumed, err := f.db.ResumeAgentRun(ctx, stopped.ID, func(id int64) string { return logPath(f.dbPath, id) })
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Agent != "claude" || resumed.ResumedFrom != stopped.ID || resumed.SessionID != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("resumed run = %+v", resumed)
	}
	if _, err := f.db.ResumeAgentRun(ctx, stopped.ID, func(int64) string { return "" }); !errors.Is(err, store.ErrAgentBusy) {
		t.Fatalf("resume while another run is active: err = %v", err)
	}
	if err := Run(ctx, f.db, f.dbPath, resumed.ID); err != nil {
		t.Fatal(err)
	}
	got, log := f.finished(t, resumed.ID)
	if got.Status != model.AgentNeedsReview || got.SessionID != "11111111-2222-4333-8444-555555555555" {
		t.Fatalf("resumed run = %+v", got)
	}
	if !strings.Contains(log, "resuming Claude Code") {
		t.Errorf("log doesn't mention resuming:\n%s", log)
	}
	args, _ := os.ReadFile(out)
	for _, want := range []string{"--resume\n11111111-2222-4333-8444-555555555555", "stopped by the user", "NOT from the beginning", "Task #"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("resumed claude arguments are missing %q:\n%s", want, args)
		}
	}
	if strings.Contains(string(args), "--session-id") {
		t.Error("a resumed run shouldn't start a new session")
	}
}

// Claude may report a different session ID (for example when resuming
// forks the session); the run follows it.
func TestRunRecordsReportedClaudeSession(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": `echo '{"type":"system","subtype":"init","session_id":"reported-session"}'
echo '{"type":"result","subtype":"success","result":"ok"}'`})
	run := f.newRun(t, "claude")
	if err := Run(context.Background(), f.db, f.dbPath, run.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.finished(t, run.ID); got.SessionID != "reported-session" {
		t.Fatalf("session ID = %q", got.SessionID)
	}
}

// Codex's session ID comes from the header it prints, and resuming passes
// it to `codex exec resume`.
func TestResumeCodex(t *testing.T) {
	f := newFixture(t, map[string]string{"codex": `
printf '%s\n' "$@" > "$TICKBOX_TEST_OUT"
echo 'OpenAI Codex' >&2
echo '--------' >&2
echo 'session id: 0199-codex-session' >&2
echo '--------' >&2
exit 1
`})
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	ctx := context.Background()
	run := f.newRun(t, "codex")
	_ = Run(ctx, f.db, f.dbPath, run.ID)
	got, _ := f.finished(t, run.ID)
	if got.Status != model.AgentFailed || got.SessionID != "0199-codex-session" || !got.CanResume() {
		t.Fatalf("failed codex run = %+v", got)
	}
	resumed, err := f.db.ResumeAgentRun(ctx, run.ID, func(id int64) string { return logPath(f.dbPath, id) })
	if err != nil {
		t.Fatal(err)
	}
	_ = Run(ctx, f.db, f.dbPath, resumed.ID)
	args, _ := os.ReadFile(out)
	if !strings.Contains(string(args), "\nresume\n0199-codex-session\nYour previous run on this task was interrupted") {
		t.Fatalf("codex wasn't resumed:\n%s", args)
	}
}

func TestResumeArgs(t *testing.T) {
	claude, _ := Lookup("claude")
	codex, _ := Lookup("codex")
	if j := strings.Join(claude.args(invocation{prompt: "p", sessionID: "s1"}), " "); !strings.Contains(j, "--session-id s1") || strings.Contains(j, "--resume") {
		t.Errorf("new claude session: %s", j)
	}
	if j := strings.Join(claude.args(invocation{prompt: "p", sessionID: "s1", resume: true}), " "); !strings.Contains(j, "--resume s1") || strings.Contains(j, "--session-id") {
		t.Errorf("resumed claude session: %s", j)
	}
	args := codex.args(invocation{prompt: "p", workdir: "/w", sessionID: "s2", resume: true, access: model.AccessGuarded})
	if j := strings.Join(args, " "); !strings.HasPrefix(j, "exec --approve-for-me") || !strings.HasSuffix(j, " resume s2 p") {
		t.Errorf("resumed codex: %s", j)
	}
	if j := strings.Join(codex.args(invocation{prompt: "p", sessionID: "s2"}), " "); strings.Contains(j, "resume") {
		t.Errorf("fresh codex run resumes: %s", j)
	}
}

func TestCodexSessionSnifferSplitWrites(t *testing.T) {
	var found []string
	var b strings.Builder
	s := &codexSessionSniffer{w: &b, found: func(id string) { found = append(found, id) }}
	for _, chunk := range []string{"model: x\nsess", "ion id: abc-1", "23\n", "session id: other\n"} {
		_, _ = s.Write([]byte(chunk))
	}
	if len(found) != 1 || found[0] != "abc-123" {
		t.Fatalf("found = %v", found)
	}
	if b.String() != "model: x\nsession id: abc-123\nsession id: other\n" {
		t.Fatalf("passed through %q", b.String())
	}
}
