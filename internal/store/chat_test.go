package store

import (
	"context"
	"errors"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestChatLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := newTimerTask(t, s, "Plan the cache")
	logFor := func(id int64) string { return t.TempDir() + "/chat.log" }

	if _, _, err := s.SendChatMessage(ctx, task.ID, "claude", "hi", logFor); !errors.Is(err, ErrNoSource) {
		t.Fatalf("send without a source folder: %v, want ErrNoSource", err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE projects SET source_path=? WHERE id=?`, t.TempDir(), task.ProjectID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SendChatMessage(ctx, task.ID, "claude", "  ", logFor); !errors.Is(err, ErrChatEmpty) {
		t.Fatalf("empty send: %v", err)
	}
	if agent, _ := s.ChatAgent(ctx, task.ID); agent != "" {
		t.Fatalf("ChatAgent() before any message = %q", agent)
	}

	user, reply, err := s.SendChatMessage(ctx, task.ID, "claude", " How should we cache? ", logFor)
	if err != nil {
		t.Fatal(err)
	}
	if user.Role != model.ChatUser || user.Body != "How should we cache?" || reply.Role != model.ChatAgent || !reply.Pending() || reply.LogPath == "" {
		t.Fatalf("SendChatMessage() = %+v, %+v", user, reply)
	}
	if _, _, err := s.SendChatMessage(ctx, task.ID, "claude", "again", logFor); !errors.Is(err, ErrChatBusy) {
		t.Fatalf("send while replying: %v, want ErrChatBusy", err)
	}
	if _, err := s.ClearChat(ctx, task.ID); !errors.Is(err, ErrChatBusy) {
		t.Fatalf("clear while replying: %v, want ErrChatBusy", err)
	}
	if pending, _ := s.PendingChatReplies(ctx); len(pending) != 1 || pending[0].ID != reply.ID {
		t.Fatalf("PendingChatReplies() = %+v", pending)
	}

	if err := s.SetChatSession(ctx, reply.ID, "sess-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishChatReply(ctx, reply.ID, model.ChatDone, " Use an LRU. ", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishChatReply(ctx, reply.ID, model.ChatCancelled, "", "late"); !errors.Is(err, ErrChatReplied) {
		t.Fatalf("finishing twice: %v, want ErrChatReplied", err)
	}
	if session, _ := s.ChatSession(ctx, task.ID, "claude", 1<<62); session != "sess-1" {
		t.Fatalf("ChatSession() = %q", session)
	}
	if session, _ := s.ChatSession(ctx, task.ID, "codex", 1<<62); session != "" {
		t.Fatalf("ChatSession(codex) = %q, want none", session)
	}
	if agent, _ := s.ChatAgent(ctx, task.ID); agent != "claude" {
		t.Fatalf("ChatAgent() = %q", agent)
	}

	// The next message continues the conversation.
	_, second, err := s.SendChatMessage(ctx, task.ID, "claude", "And invalidation?", logFor)
	if err != nil {
		t.Fatal(err)
	}
	if session, _ := s.ChatSession(ctx, task.ID, "claude", second.ID); session != "sess-1" {
		t.Fatalf("ChatSession() for the follow-up = %q", session)
	}
	if err := s.FinishChatReply(ctx, second.ID, model.ChatFailed, "", "boom"); err != nil {
		t.Fatal(err)
	}
	messages, err := s.ChatMessages(ctx, task.ID)
	if err != nil || len(messages) != 4 {
		t.Fatalf("ChatMessages() = %d messages, %v", len(messages), err)
	}
	if messages[1].Body != "Use an LRU." || messages[1].Status != model.ChatDone || messages[3].Error != "boom" {
		t.Fatalf("messages = %+v", messages)
	}

	logs, err := s.ClearChat(ctx, task.ID)
	if err != nil || len(logs) != 2 {
		t.Fatalf("ClearChat() = %v, %v", logs, err)
	}
	if messages, _ := s.ChatMessages(ctx, task.ID); len(messages) != 0 {
		t.Fatalf("after clear: %+v", messages)
	}

	// Deleting the task deletes its conversation.
	if _, _, err := s.SendChatMessage(ctx, task.ID, "codex", "hi", logFor); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	if pending, _ := s.PendingChatReplies(ctx); len(pending) != 0 {
		t.Fatalf("messages outlived their task: %+v", pending)
	}
}

func TestAssistantChatIsSeparateFromTasks(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := newTimerTask(t, s, "Plan the cache")
	if _, err := s.DB.ExecContext(ctx, `UPDATE projects SET source_path=? WHERE id=?`, t.TempDir(), task.ProjectID); err != nil {
		t.Fatal(err)
	}
	logFor := func(id int64) string { return t.TempDir() + "/chat.log" }

	// The assistant needs no project or source folder.
	_, reply, err := s.SendChatMessage(ctx, AssistantChat, "claude", "What's due today?", logFor)
	if err != nil {
		t.Fatal(err)
	}
	if reply.TaskID != AssistantChat {
		t.Fatalf("reply.TaskID = %d", reply.TaskID)
	}
	// A task's conversation isn't blocked by the assistant replying.
	if _, _, err := s.SendChatMessage(ctx, task.ID, "codex", "hi", logFor); err != nil {
		t.Fatalf("task send while the assistant replies: %v", err)
	}
	if _, _, err := s.SendChatMessage(ctx, AssistantChat, "claude", "again", logFor); !errors.Is(err, ErrChatBusy) {
		t.Fatalf("assistant send while replying: %v, want ErrChatBusy", err)
	}
	got, err := s.ChatMessage(ctx, reply.ID)
	if err != nil || got.TaskID != AssistantChat {
		t.Fatalf("ChatMessage() = %+v, %v", got, err)
	}
	if msgs, _ := s.ChatMessages(ctx, AssistantChat); len(msgs) != 2 {
		t.Fatalf("assistant messages = %d, want 2", len(msgs))
	}
	if msgs, _ := s.ChatMessages(ctx, task.ID); len(msgs) != 2 {
		t.Fatalf("task messages = %d, want 2", len(msgs))
	}
	if agent, _ := s.ChatAgent(ctx, AssistantChat); agent != "claude" {
		t.Fatalf("ChatAgent(assistant) = %q", agent)
	}
	if err := s.FinishChatReply(ctx, reply.ID, model.ChatDone, "Nothing.", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClearChat(ctx, AssistantChat); err != nil {
		t.Fatal(err)
	}
	if msgs, _ := s.ChatMessages(ctx, AssistantChat); len(msgs) != 0 {
		t.Fatalf("assistant messages after clear = %d", len(msgs))
	}
	if msgs, _ := s.ChatMessages(ctx, task.ID); len(msgs) != 2 {
		t.Fatalf("clearing the assistant touched the task's conversation: %d", len(msgs))
	}
}
