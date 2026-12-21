package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func TestConversationService(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	if _, err := db.DB.Exec(`UPDATE projects SET source_path=?`, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var projectID int64
	if err := db.DB.QueryRow(`SELECT id FROM projects LIMIT 1`).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: projectID, Title: "Discuss the API", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	logDir := t.TempDir()
	oldSend, oldStop := sendChat, stopChat
	t.Cleanup(func() { sendChat, stopChat = oldSend, oldStop })
	sendChat = func(ctx context.Context, db *store.Store, _ string, taskID int64, kind, body string) (model.ChatMessage, error) {
		if kind == "" {
			kind = "claude"
		}
		_, reply, err := db.SendChatMessage(ctx, taskID, kind, body, func(id int64) string { return filepath.Join(logDir, "chat.log") })
		if err == nil {
			_ = os.WriteFile(reply.LogPath, []byte("→ Read /x/api.go\n"), 0o600)
			err = db.SetChatPID(ctx, reply.ID, os.Getpid())
		}
		return reply, err
	}
	stopChat = func(ctx context.Context, db *store.Store, reply model.ChatMessage) error {
		return db.FinishChatReply(ctx, reply.ID, model.ChatCancelled, "", "Stopped by you.")
	}

	convo, err := svc.Conversation(task.ID)
	if err != nil || convo.Locked || len(convo.Messages) != 0 {
		t.Fatalf("Conversation() before any message = %+v, %v", convo, err)
	}
	if _, err := svc.StopChat(task.ID); err == nil {
		t.Fatal("StopChat() with nothing pending succeeded")
	}
	if _, err := svc.SendChat(task.ID, "claude", "What endpoints do we need?"); err != nil {
		t.Fatal(err)
	}
	convo, err = svc.Conversation(task.ID)
	if err != nil || !convo.Locked || !convo.Pending || len(convo.Messages) != 2 || convo.Agent != "claude" {
		t.Fatalf("Conversation() = %+v, %v", convo, err)
	}
	reply := convo.Messages[1]
	if reply.Activity != "Reading api.go" || reply.LogPath != "" {
		t.Fatalf("pending reply = %+v; want its activity and no log path", reply)
	}
	if _, err := svc.ClearChat(task.ID); err == nil {
		t.Fatal("ClearChat() while replying succeeded")
	}
	if _, err := svc.StopChat(task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ClearChat(task.ID); err != nil {
		t.Fatal(err)
	}
	if convo, _ = svc.Conversation(task.ID); len(convo.Messages) != 0 || convo.Locked {
		t.Fatalf("after clear: %+v", convo)
	}
}

func TestAssistantConversationService(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	convo, err := svc.Conversation(store.AssistantChat)
	if err != nil {
		t.Fatalf("Conversation(assistant): %v", err)
	}
	if convo.TaskID != store.AssistantChat || len(convo.Messages) != 0 || convo.Locked {
		t.Fatalf("empty assistant conversation = %+v", convo)
	}
	_, reply, err := db.SendChatMessage(ctx, store.AssistantChat, "claude", "hello", func(int64) string { return filepath.Join(t.TempDir(), "a.log") })
	if err != nil {
		t.Fatal(err)
	}
	if err := db.FinishChatReply(ctx, reply.ID, model.ChatDone, "Hi!", ""); err != nil {
		t.Fatal(err)
	}
	convo, err = svc.Conversation(store.AssistantChat)
	if err != nil || len(convo.Messages) != 2 || !convo.Locked || convo.Agent != "claude" {
		t.Fatalf("assistant conversation = %+v, %v", convo, err)
	}
	if _, err := svc.ClearChat(store.AssistantChat); err != nil {
		t.Fatal(err)
	}
}
