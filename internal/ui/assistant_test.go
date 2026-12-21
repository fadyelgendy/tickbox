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

func TestAssistantOpensFromAnywhere(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	var sentTo []int64
	sendChat = func(ctx context.Context, db *store.Store, _ string, taskID int64, kind, body string) (model.ChatMessage, error) {
		sentTo = append(sentTo, taskID)
		_, reply, err := db.SendChatMessage(ctx, taskID, "claude", body, func(int64) string { return t.TempDir() + "/c.log" })
		if err != nil {
			return reply, err
		}
		return reply, db.FinishChatReply(ctx, reply.ID, model.ChatDone, "You have **2** tasks due today.", "")
	}
	t.Cleanup(func() { sendChat = agent.SendChat })

	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 130, Height: 36})
	ctrlG := tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}
	if ctrlG.String() != "ctrl+g" {
		t.Fatalf("ctrl+g key is %q", ctrlG.String())
	}

	// It opens over the task form too, where keys normally go to the form.
	app = applyUpdate(t, app, keyPress("a", 'a'))
	if app.screen != screenForm {
		t.Fatal("a didn't open the task form")
	}
	app, cmd := appUpdate(t, app, ctrlG)
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if !app.assistant.open {
		t.Fatal("ctrl+g didn't open the assistant")
	}
	plain := ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "ASSISTANT") || !strings.Contains(plain, "Ask anything") {
		t.Fatalf("assistant panel missing:\n%s", plain)
	}

	// Keys go to the assistant's message box, not the form behind it.
	app = typeText(t, app, "what is due?")
	if got := app.form.title.Value(); got != "" {
		t.Fatalf("typing reached the form: %q", got)
	}
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	for _, msg := range runCommand(t, cmd) {
		app, cmd = appUpdate(t, app, msg)
		for _, msg := range runCommand(t, cmd) {
			app = applyUpdate(t, app, msg)
		}
	}
	if len(sentTo) != 1 || sentTo[0] != store.AssistantChat {
		t.Fatalf("sent to %v, want the assistant", sentTo)
	}
	plain = ansi.Strip(app.View().Content)
	if !strings.Contains(plain, "what is due?") || !strings.Contains(plain, "tasks due today") {
		t.Fatalf("reply not shown:\n%s", plain)
	}
	if msgs, _ := db.ChatMessages(ctx, store.AssistantChat); len(msgs) != 2 {
		t.Fatalf("assistant messages = %d", len(msgs))
	}

	// esc closes it and leaves the form as it was.
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.assistant.open || app.screen != screenForm {
		t.Fatalf("esc: assistant open=%v, screen=%v", app.assistant.open, app.screen)
	}
	if strings.Contains(ansi.Strip(app.View().Content), "ASSISTANT") {
		t.Fatal("assistant still drawn after esc")
	}
}
