package ui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// Conversation mode in the task details screen: c swaps the right column
// to a conversation with an AI agent about the task, with a message box
// under it. The agent replies read-only; see agent.SendChat.

// Hooks into the agent package's conversation mode, replaced in tests.
var (
	sendChat  = agent.SendChat
	stopChat  = agent.StopChat
	clearChat = agent.ClearChat
)

// chatInputRows is how many lines the message box shows.
const chatInputRows = 3

type chatLoadedMsg struct {
	taskID   int64
	messages []model.ChatMessage
	agent    string
	err      error
}

type chatSentMsg struct {
	taskID int64
	err    error
}

type chatActionMsg struct {
	taskID  int64
	message string
	err     error
}

func newChatInput() textarea.Model {
	area := newFormTextarea("Ask the agent about this task…")
	area.SetHeight(chatInputRows)
	area.MaxHeight = 0
	area.CharLimit = 0
	return area
}

func loadChat(taskID int64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		messages, err := currentStore.ChatMessages(ctx, taskID)
		if err != nil {
			return chatLoadedMsg{taskID: taskID, err: err}
		}
		for i := range messages {
			if messages[i].Pending() {
				messages[i].Activity = agent.ChatActivity(messages[i].LogPath)
			}
		}
		name := ""
		if taskID == store.AssistantChat {
			name = agent.ChatAgentFor(ctx, currentStore, model.Task{})
		} else if task, err := currentStore.Task(ctx, taskID); err == nil {
			name = agent.ChatAgentFor(ctx, currentStore, task)
		}
		return chatLoadedMsg{taskID: taskID, messages: messages, agent: name}
	}
}

func sendChatCmd(dbPath string, taskID int64, body string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := sendChat(ctx, currentStore, dbPath, taskID, "", body)
		return chatSentMsg{taskID: taskID, err: err}
	}
}

func stopChatCmd(taskID int64, reply model.ChatMessage) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := stopChat(ctx, currentStore, reply); err != nil {
			return chatActionMsg{taskID: taskID, err: err}
		}
		return chatActionMsg{taskID: taskID, message: "■ Stopped " + agent.Name(reply.Agent)}
	}
}

func clearChatCmd(taskID int64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := clearChat(ctx, currentStore, taskID); err != nil {
			return chatActionMsg{taskID: taskID, err: err}
		}
		return chatActionMsg{taskID: taskID, message: "✓ Cleared the conversation"}
	}
}

// chatPendingReply is the reply the agent is writing, if any.
func (d taskDetailScreen) chatPendingReply() (model.ChatMessage, bool) {
	for i := len(d.chat) - 1; i >= 0; i-- {
		if d.chat[i].Pending() {
			return d.chat[i], true
		}
	}
	return model.ChatMessage{}, false
}

// openChat shows the conversation in the right column and starts typing.
func (a App) openChat() (tea.Model, tea.Cmd) {
	d := &a.taskDetail
	first := !d.chatOpen
	d.chatOpen = true
	d.focus = taskDetailRight
	d.typing = true
	d.chatClearArmed = false
	cmd := d.chatInput.Focus()
	a.sizeTaskDetail()
	a.refreshTaskDetailContent()
	if first {
		d.rightVP.GotoBottom()
		return a, tea.Batch(cmd, loadChat(d.taskID))
	}
	return a, cmd
}

// closeChat shows the agent stream in the right column again.
func (a App) closeChat() (tea.Model, tea.Cmd) {
	d := &a.taskDetail
	d.chatOpen = false
	d.typing = false
	d.chatInput.Blur()
	a.sizeTaskDetail()
	a.refreshTaskDetailContent()
	a.taskDetail.rightVP.GotoBottom()
	return a, nil
}

func (a App) updateChatLoaded(msg chatLoadedMsg) (tea.Model, tea.Cmd) {
	if msg.taskID == store.AssistantChat {
		return a.updateAssistantLoaded(msg)
	}
	d := &a.taskDetail
	if !d.open || msg.taskID != d.taskID {
		return a, nil
	}
	if msg.err != nil {
		d.chatErr = msg.err.Error()
	} else {
		d.chatErr = ""
		d.chat = msg.messages
		d.chatAgent = msg.agent
	}
	d.chatLoaded = true
	follow := d.rightVP.AtBottom()
	a.refreshTaskDetailContent()
	if follow && d.chatOpen {
		d.rightVP.GotoBottom()
	}
	return a, nil
}

func (a App) updateChatSent(msg chatSentMsg) (tea.Model, tea.Cmd) {
	if msg.taskID == store.AssistantChat {
		return a.updateAssistantSent(msg)
	}
	d := &a.taskDetail
	if !d.open || msg.taskID != d.taskID {
		return a, nil
	}
	d.chatSending = false
	if msg.err != nil {
		d.chatInput.SetValue(d.chatDraft)
		a.errorText = msg.err.Error()
		return a, nil
	}
	d.chatDraft = ""
	return a, loadChat(d.taskID)
}

func (a App) updateChatAction(msg chatActionMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		a.errorText = msg.err.Error()
		return a, loadChat(msg.taskID)
	}
	cmd := a.showToast(msg.message)
	return a, tea.Batch(cmd, loadChat(msg.taskID))
}

// updateChatInput handles keys while typing a message.
func (a App) updateChatInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.taskDetail
	switch msg.String() {
	case "esc":
		d.typing = false
		d.chatInput.Blur()
		return a, nil
	case "enter":
		return a.sendChatMessage()
	case "ctrl+x":
		return a.stopChatReply()
	case "alt+enter", "ctrl+j", "shift+enter":
		d.chatInput.InsertString("\n")
		return a, nil
	case "pgup", "pgdown":
		var cmd tea.Cmd
		d.rightVP, cmd = d.rightVP.Update(msg)
		return a, cmd
	}
	var cmd tea.Cmd
	d.chatInput, cmd = d.chatInput.Update(msg)
	return a, cmd
}

func (a App) updateChatPaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.taskDetail.chatInput, cmd = a.taskDetail.chatInput.Update(msg)
	return a, cmd
}

func (a App) sendChatMessage() (tea.Model, tea.Cmd) {
	d := &a.taskDetail
	body := strings.TrimSpace(d.chatInput.Value())
	switch {
	case body == "":
		return a, nil
	case d.chatSending:
		return a, nil
	case a.projectSource(d.task.ProjectID) == "":
		a.errorText = "Set this project's source folder in its agent settings to talk with an agent about the task."
		return a, nil
	}
	if _, busy := d.chatPendingReply(); busy {
		a.errorText = "The agent is still replying; wait for it or stop it with ctrl+x."
		return a, nil
	}
	a.errorText = ""
	d.chatDraft = d.chatInput.Value()
	d.chatInput.Reset()
	d.chatSending = true
	// Show the message right away; the reload replaces it.
	now := time.Now()
	d.chat = append(d.chat,
		model.ChatMessage{ID: -1, TaskID: d.taskID, Role: model.ChatUser, Body: body, Status: model.ChatDone, CreatedAt: now},
		model.ChatMessage{ID: -2, TaskID: d.taskID, Role: model.ChatAgent, Agent: d.chatAgent, Status: model.ChatPending, CreatedAt: now},
	)
	a.refreshTaskDetailContent()
	d.rightVP.GotoBottom()
	return a, sendChatCmd(a.dbPath, d.taskID, body)
}

func (a App) stopChatReply() (tea.Model, tea.Cmd) {
	reply, ok := a.taskDetail.chatPendingReply()
	if !ok || reply.ID < 0 {
		return a, nil
	}
	return a, stopChatCmd(a.taskDetail.taskID, reply)
}

// clearChatConversation deletes the conversation; it asks for a second
// press first.
func (a App) clearChatConversation() (tea.Model, tea.Cmd) {
	d := &a.taskDetail
	if len(d.chat) == 0 {
		return a, nil
	}
	if _, busy := d.chatPendingReply(); busy {
		a.errorText = "The agent is still replying; stop it with ctrl+x first."
		return a, nil
	}
	if !d.chatClearArmed {
		d.chatClearArmed = true
		return a, a.showToast("Press ctrl+n again to clear the conversation and start over")
	}
	d.chatClearArmed = false
	return a, clearChatCmd(d.taskID)
}

// chatHeading is the right column's heading and badge in conversation mode.
func (a App) chatHeading() (string, string) {
	d := a.taskDetail
	name := d.chatAgent
	for i := len(d.chat) - 1; i >= 0; i-- {
		if d.chat[i].Agent != "" {
			name = d.chat[i].Agent
			break
		}
	}
	heading := headingStyle.Render("CONVERSATION")
	if name != "" {
		heading += mutedStyle.Render(" · " + agent.Name(name))
	}
	badge := mutedStyle.Render("read-only")
	if _, busy := d.chatPendingReply(); busy {
		badge = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("● replying")
	}
	return heading, badge
}

// chatContent renders the conversation for the right column.
func (a App) chatContent(width int) string {
	d := a.taskDetail
	if d.chatErr != "" {
		return errorStyle.Render(wrapText("Couldn't load the conversation: "+d.chatErr, width))
	}
	if !d.chatLoaded {
		return mutedStyle.Render("Loading the conversation…")
	}
	if len(d.chat) == 0 {
		name := "an agent"
		if d.chatAgent != "" {
			name = agent.Name(d.chatAgent)
		}
		lines := []string{
			brightStyle.Render("Talk it through"),
			"",
			mutedStyle.Render(wrapText("Plan or discuss this task with "+name+". It can read the project to answer, but won't change anything. When you assign an agent, it gets this conversation.", width)),
		}
		if a.projectSource(d.task.ProjectID) == "" {
			lines = append(lines, "", errorStyle.Render(wrapText("Set this project's source folder in its agent settings first.", width)))
		} else if d.chatAgent == "" {
			lines = append(lines, "", errorStyle.Render(wrapText("No AI agent is available: install Claude Code or Codex, or enable one with the Agents screen.", width)))
		}
		return strings.Join(lines, "\n")
	}
	return chatMessagesView(d.chat, width)
}

// chatMessagesView renders a conversation's messages, ending with a blank
// line above the message box.
func chatMessagesView(messages []model.ChatMessage, width int) string {
	userStyle := lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Bold(true)
	agentStyle := lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true)
	bodyWidth := max(width-2, 8)
	var parts []string
	for _, m := range messages {
		stamp := mutedStyle.Render(" · " + m.CreatedAt.Local().Format("15:04"))
		if m.Role == model.ChatUser {
			body := indent(textStyle.Render(wrapText(m.Body, bodyWidth)), 2)
			parts = append(parts, userStyle.Render("▍You")+stamp, body, "")
			continue
		}
		head := agentStyle.Render("▍" + agent.Name(m.Agent))
		switch m.Status {
		case model.ChatPending:
			activity := m.Activity
			if activity == "" {
				activity = "Thinking"
			}
			parts = append(parts, head,
				indent(lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Render("● ")+mutedStyle.Render(truncate(activity, max(bodyWidth-14, 8))+"…")+faintStyle.Render("  ctrl+x stop"), 2), "")
		case model.ChatDone:
			if m.EndedAt != nil {
				stamp = mutedStyle.Render(" · " + m.EndedAt.Local().Format("15:04"))
			}
			parts = append(parts, head+stamp, indent(renderNotes(m.Body, bodyWidth), 2), "")
		case model.ChatCancelled:
			parts = append(parts, head+stamp, indent(mutedStyle.Render("Stopped before it replied."), 2), "")
		default:
			reason := m.Error
			if reason == "" {
				reason = "The agent failed to reply."
			}
			parts = append(parts, head+stamp, indent(errorStyle.Render(wrapText("✗ "+reason, bodyWidth)), 2), "")
		}
	}
	return strings.Join(parts, "\n")
}

func indent(text string, n int) string {
	pad := strings.Repeat(" ", n)
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = pad + l
	}
	return strings.Join(lines, "\n")
}

// chatInputView is the message box under the conversation.
func (a App) chatInputView(width int) string {
	d := a.taskDetail
	rule := faintStyle.Render(strings.Repeat("─", max(width, 4)))
	if !d.typing {
		hint := keyStyle.Render("c") + mutedStyle.Render(" write a message")
		if len(d.chat) > 0 {
			hint += mutedStyle.Render("  ·  ") + keyStyle.Render("ctrl+n") + mutedStyle.Render(" new conversation")
		}
		hint += mutedStyle.Render("  ·  ") + keyStyle.Render("C") + mutedStyle.Render(" agent stream")
		lines := []string{rule, lipgloss.NewStyle().MaxWidth(width).Render(hint)}
		for len(lines) < chatInputRows+1 {
			lines = append(lines, "")
		}
		return strings.Join(lines, "\n")
	}
	return rule + "\n" + d.chatInput.View()
}
