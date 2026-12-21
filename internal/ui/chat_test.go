package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func TestTaskDetailConversation(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	if _, err := db.DB.Exec(`UPDATE projects SET source_path=? WHERE id=1`, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	task := model.Task{ProjectID: 1, Title: "Plan the cache", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	var sent []string
	sendChat = func(ctx context.Context, db *store.Store, _ string, taskID int64, kind, body string) (model.ChatMessage, error) {
		sent = append(sent, body)
		_, reply, err := db.SendChatMessage(ctx, taskID, "claude", body, func(int64) string { return t.TempDir() + "/c.log" })
		if err != nil {
			return reply, err
		}
		return reply, db.FinishChatReply(ctx, reply.ID, model.ChatDone, "Use an **LRU** cache.", "")
	}
	t.Cleanup(func() { sendChat = agent.SendChat })

	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 130, Height: 36})
	loaded, _ := db.Task(ctx, task.ID)
	opened, cmd := app.openTaskDetail(loaded)
	app = opened.(App)
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if !app.taskDetail.open {
		t.Fatal("task details didn't open")
	}
	plain := ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "c talk") {
		t.Fatalf("task details don't offer the conversation:\n%s", plain)
	}

	app = applyUpdate(t, app, keyPress("c", 'c'))
	if !app.taskDetail.chatOpen || !app.taskDetail.typing {
		t.Fatalf("c didn't open the conversation: open=%v typing=%v", app.taskDetail.chatOpen, app.taskDetail.typing)
	}
	plain = ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "CONVERSATION") || !strings.Contains(plain, "Talk it through") {
		t.Fatalf("conversation pane missing:\n%s", plain)
	}

	// Typing goes to the message box: q doesn't quit, x doesn't tick.
	app = typeText(t, app, "quick question")
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	if plain := ansi.Strip(app.View().Content); !strings.Contains(plain, "quick question") || !strings.Contains(plain, "Thinking") {
		t.Fatalf("sent message not shown right away:\n%s", plain)
	}
	for _, msg := range runCommand(t, cmd) {
		app, cmd = appUpdate(t, app, msg)
		for _, msg := range runCommand(t, cmd) {
			app = applyUpdate(t, app, msg)
		}
	}
	if len(sent) != 1 || sent[0] != "quick question" {
		t.Fatalf("sent = %q", sent)
	}
	plain = ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "LRU") || !strings.Contains(plain, "You") || strings.Contains(plain, "Thinking") {
		t.Fatalf("reply not shown:\n%s", plain)
	}
	if got, _ := db.Task(ctx, task.ID); got.Status != model.StatusTodo {
		t.Fatalf("typing changed the task: %s", got.Status)
	}

	// esc stops typing; C goes back to the agent stream.
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.taskDetail.typing || !app.taskDetail.open {
		t.Fatalf("esc: typing=%v open=%v", app.taskDetail.typing, app.taskDetail.open)
	}
	app = applyUpdate(t, app, keyPress("C", 'C'))
	if app.taskDetail.chatOpen || !strings.Contains(ansi.Strip(app.View().Content), "AGENT STREAM") {
		t.Fatalf("C didn't go back to the agent stream")
	}
}
