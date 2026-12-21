package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestChatArgsAreReadOnly(t *testing.T) {
	claude, _ := Lookup("claude")
	codex, _ := Lookup("codex")
	j := strings.Join(claude.args(invocation{prompt: "p", sessionID: "s1", resume: true, readOnly: true, access: model.AccessGuarded}), " ")
	if !strings.Contains(j, "--permission-mode default") || !strings.Contains(j, "--disallowedTools Edit,Write,NotebookEdit,mcp__tickbox__ask_user") || strings.Contains(j, "--permission-prompt-tool") || !strings.Contains(j, "--resume s1") {
		t.Errorf("claude conversation args: %s", j)
	}
	j = strings.Join(codex.args(invocation{prompt: "p", workdir: "/w", sessionID: "s2", resume: true, readOnly: true}), " ")
	if !strings.HasPrefix(j, `exec --config=sandbox_mode="read-only"`) || strings.Contains(j, "dangerously") || !strings.HasSuffix(j, " resume s2 p") {
		t.Errorf("codex conversation args: %s", j)
	}
}

func TestChatPrompts(t *testing.T) {
	task := model.Task{ID: 7, Title: "Add caching", Notes: "Keep it simple", Subtasks: []model.Subtask{{ID: 3, Title: "Pick a library"}}}
	project := model.Project{Name: "api", SourcePath: "/src/api", AgentRules: "Use Go"}
	p := ChatPromptFor(task, project, model.AgentSettings{}, "  What do you suggest?  ")
	for _, want := range []string{"Task #7: Add caching", "Keep it simple", "3: Pick a library", "Use Go", "/src/api", "read-only", "What do you suggest?"} {
		if !strings.Contains(p, want) {
			t.Errorf("chat prompt is missing %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "How to work:") || strings.Contains(p, "You are working on a task") {
		t.Errorf("chat prompt tells the agent to do the work:\n%s", p)
	}
	if got := ChatFollowUpPrompt("  next \n"); got != "next" {
		t.Errorf("ChatFollowUpPrompt() = %q", got)
	}
}

func TestConversationForPrompt(t *testing.T) {
	if got := ConversationForPrompt(nil); got != "" {
		t.Fatalf("no conversation: %q", got)
	}
	messages := []model.ChatMessage{
		{Role: model.ChatUser, Body: "Should we use Redis?", Status: model.ChatDone},
		{Role: model.ChatAgent, Agent: "claude", Body: "No, an in-process LRU is enough.", Status: model.ChatDone},
		{Role: model.ChatUser, Body: "ok", Status: model.ChatDone},
		{Role: model.ChatAgent, Agent: "claude", Status: model.ChatFailed, Error: "boom"},
	}
	got := ConversationForPrompt(messages)
	for _, want := range []string{"<conversation>", "[User]\nShould we use Redis?", "[Claude Code]\nNo, an in-process LRU is enough."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "boom") || strings.Contains(got, "left out") {
		t.Errorf("failed reply or truncation note included:\n%s", got)
	}
	long := []model.ChatMessage{
		{Role: model.ChatUser, Body: "first " + strings.Repeat("x", maxConversationInPrompt), Status: model.ChatDone},
		{Role: model.ChatUser, Body: "latest", Status: model.ChatDone},
	}
	got = ConversationForPrompt(long)
	if strings.Contains(got, "first") || !strings.Contains(got, "latest") || !strings.Contains(got, "earlier messages left out") {
		t.Errorf("long conversation not trimmed from the start:\n%.300s", got)
	}
}

func TestChatActivity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chat.log")
	if got := ChatActivity(path); got != "" {
		t.Fatalf("missing log: %q", got)
	}
	log := "tickbox: replying\n→ Read /src/api/cache.go\n\nSome thought\n→ Grep TODO\n"
	if err := os.WriteFile(path, []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ChatActivity(path); got != "Searching for TODO" {
		t.Errorf("ChatActivity() = %q", got)
	}
	for in, want := range map[string]string{
		"Read /src/api/cache.go":        "Reading cache.go",
		"mcp__tickbox__add_subtask Foo": "Updating the task",
		"WebSearch":                     "Searching the web for…",
		"Frobnicate x":                  "Using Frobnicate x",
	} {
		if got := toolActivity(in); got != want {
			t.Errorf("toolActivity(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRunChatContinuesSessionAndFeedsTheRun(t *testing.T) {
	f := newFixture(t, map[string]string{"claude": claudeSuccess})
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "out")
	t.Setenv("TICKBOX_TEST_OUT", out)
	send := func(body string) model.ChatMessage {
		t.Helper()
		_, reply, err := f.db.SendChatMessage(ctx, f.task.ID, "claude", body, func(id int64) string { return chatLogPath(f.dbPath, id) })
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(reply.LogPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := RunChat(ctx, f.db, f.dbPath, reply.ID); err != nil {
			t.Fatalf("RunChat() = %v", err)
		}
		got, err := f.db.ChatMessage(ctx, reply.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != model.ChatDone || got.Body != "Fixed the refresh race." || got.SessionID == "" {
			log, _ := os.ReadFile(reply.LogPath)
			t.Fatalf("reply = %+v; log:\n%s", got, log)
		}
		return got
	}

	first := send("How would you fix this?")
	args, _ := os.ReadFile(out)
	for _, want := range []string{"--permission-mode\ndefault\n", "--session-id\n" + first.SessionID + "\n", "How would you fix this?", "read-only"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("first message args missing %q:\n%s", want, args)
		}
	}

	second := send("Sounds good, add the steps")
	args, _ = os.ReadFile(out)
	if !strings.Contains(string(args), "--resume\n"+first.SessionID+"\n") || !strings.Contains(string(args), "-p\nSounds good, add the steps\n") {
		t.Errorf("follow-up didn't continue the session:\n%s", args)
	}
	if second.SessionID != first.SessionID {
		t.Errorf("session changed: %q -> %q", first.SessionID, second.SessionID)
	}

	// Talking doesn't start the task or its timer.
	task, _ := f.db.Task(ctx, f.task.ID)
	if task.Status != model.StatusTodo || task.Running() != nil {
		t.Errorf("conversation changed the task: status %s, running %v", task.Status, task.Running())
	}

	// An agent assigned afterwards gets the conversation.
	run := f.newRun(t, "claude")
	if err := Run(ctx, f.db, f.dbPath, run.ID); err != nil {
		t.Fatal(err)
	}
	args, _ = os.ReadFile(out)
	for _, want := range []string{"<conversation>", "[User]\nHow would you fix this?", "[Claude Code]\nFixed the refresh race."} {
		if !strings.Contains(string(args), want) {
			t.Errorf("run prompt missing %q:\n%s", want, args)
		}
	}
}
