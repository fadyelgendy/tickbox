package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// The assistant: a chat with an AI agent outside of any task, in a panel
// over whatever screen is open. ctrl+g opens and closes it from anywhere;
// while it is open, keys go to its message box. It shares conversation
// mode's machinery (see chat.go) with the conversation stored under no task.

type assistantPanel struct {
	open       bool
	input      textarea.Model
	vp         viewport.Model
	messages   []model.ChatMessage
	loaded     bool
	err        string
	agent      string // who a new conversation would be with
	sending    bool
	draft      string // the message being sent, restored if it fails
	clearArmed bool
}

func newAssistantPanel() assistantPanel {
	input := newChatInput()
	input.Placeholder = "Ask anything…"
	return assistantPanel{input: input, vp: viewport.New()}
}

// assistantTop is the screen row the panel starts on: under the header.
func (a App) assistantTop() int {
	return a.verticalMargin() + 1
}

// assistantGeometry is the panel's outer size: centred, between the header
// and the status line.
func (a App) assistantGeometry() (int, int) {
	width := min(max(a.width-4, 30), 100)
	height := max(a.height-a.assistantTop()-2-a.verticalMargin(), 12)
	return width, height
}

// overAssistant draws the panel over base.
func (a App) overAssistant(base string) string {
	lines := strings.Split(base, "\n")
	panel := strings.Split(a.assistantView(), "\n")
	width := lipgloss.Width(panel[0])
	x := max((a.width-width)/2, 0)
	for i, line := range panel {
		row := a.assistantTop() + i
		if row >= len(lines) {
			break
		}
		left := padRight(ansi.Cut(lines[row], 0, x), x)
		right := ansi.Cut(lines[row], x+width, a.width)
		lines[row] = left + line + right
	}
	return strings.Join(lines, "\n")
}

// assistantViewportHeight is how many conversation lines fit above the
// message box: the panel minus its border, heading, blank line, the box
// with its rule, and the key hints.
func (a App) assistantViewportHeight() int {
	_, height := a.assistantGeometry()
	return max(height-2-2-(chatInputRows+1)-1, 3)
}

func (a *App) sizeAssistant() {
	width, _ := a.assistantGeometry()
	inner := max(width-4, 10)
	a.assistant.vp.SetWidth(inner)
	a.assistant.vp.SetHeight(a.assistantViewportHeight())
	a.assistant.input.SetWidth(inner)
}

func (a *App) refreshAssistantContent() {
	p := &a.assistant
	follow := p.vp.AtBottom()
	p.vp.SetContent(a.assistantContent(max(p.vp.Width(), 10)))
	if follow {
		p.vp.GotoBottom()
	}
}

// toggleAssistant opens the assistant, ready to type, or closes it.
func (a App) toggleAssistant() (tea.Model, tea.Cmd) {
	if a.assistant.open {
		return a.closeAssistant()
	}
	if a.assistant.input.Width() == 0 && a.assistant.vp.Width() == 0 {
		a.assistant = newAssistantPanel()
	}
	p := &a.assistant
	p.open = true
	p.clearArmed = false
	cmd := p.input.Focus()
	a.sizeAssistant()
	a.refreshAssistantContent()
	p.vp.GotoBottom()
	return a, tea.Batch(cmd, loadChat(store.AssistantChat))
}

func (a App) closeAssistant() (tea.Model, tea.Cmd) {
	a.assistant.open = false
	a.assistant.input.Blur()
	return a, nil
}

func (p assistantPanel) pendingReply() (model.ChatMessage, bool) {
	for i := len(p.messages) - 1; i >= 0; i-- {
		if p.messages[i].Pending() {
			return p.messages[i], true
		}
	}
	return model.ChatMessage{}, false
}

func (a App) updateAssistantLoaded(msg chatLoadedMsg) (tea.Model, tea.Cmd) {
	p := &a.assistant
	if msg.err != nil {
		p.err = msg.err.Error()
	} else {
		p.err = ""
		if !p.sending {
			p.messages = msg.messages
		}
		p.agent = msg.agent
	}
	p.loaded = true
	a.refreshAssistantContent()
	return a, nil
}

func (a App) updateAssistantSent(msg chatSentMsg) (tea.Model, tea.Cmd) {
	p := &a.assistant
	p.sending = false
	if msg.err != nil {
		p.input.SetValue(p.draft)
		a.errorText = msg.err.Error()
		return a, loadChat(store.AssistantChat)
	}
	p.draft = ""
	return a, loadChat(store.AssistantChat)
}

// updateAssistantKey handles every key while the assistant is open.
func (a App) updateAssistantKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &a.assistant
	if msg.String() != "ctrl+n" {
		p.clearArmed = false
	}
	switch msg.String() {
	case "esc":
		return a.closeAssistant()
	case "enter":
		return a.sendAssistantMessage()
	case "ctrl+x":
		reply, ok := p.pendingReply()
		if !ok || reply.ID < 0 {
			return a, nil
		}
		return a, stopChatCmd(store.AssistantChat, reply)
	case "ctrl+n":
		return a.clearAssistant()
	case "alt+enter", "ctrl+j", "shift+enter":
		p.input.InsertString("\n")
		return a, nil
	case "pgup", "pgdown", "ctrl+up", "ctrl+down":
		switch msg.String() {
		case "ctrl+up":
			p.vp.ScrollUp(3)
		case "ctrl+down":
			p.vp.ScrollDown(3)
		default:
			var cmd tea.Cmd
			p.vp, cmd = p.vp.Update(msg)
			return a, cmd
		}
		return a, nil
	}
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return a, cmd
}

func (a App) updateAssistantPaste(msg tea.PasteMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	a.assistant.input, cmd = a.assistant.input.Update(msg)
	return a, cmd
}

func (a App) updateAssistantMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if wheel, ok := msg.(tea.MouseWheelMsg); ok {
		switch wheel.Button {
		case tea.MouseWheelUp:
			a.assistant.vp.ScrollUp(3)
		case tea.MouseWheelDown:
			a.assistant.vp.ScrollDown(3)
		}
	}
	return a, nil
}

func (a App) sendAssistantMessage() (tea.Model, tea.Cmd) {
	p := &a.assistant
	body := strings.TrimSpace(p.input.Value())
	if body == "" || p.sending {
		return a, nil
	}
	if _, busy := p.pendingReply(); busy {
		a.errorText = "The assistant is still replying; wait for it or stop it with ctrl+x."
		return a, nil
	}
	a.errorText = ""
	p.draft = p.input.Value()
	p.input.Reset()
	p.sending = true
	// Show the message right away; the reload replaces it.
	now := time.Now()
	p.messages = append(p.messages,
		model.ChatMessage{ID: -1, Role: model.ChatUser, Body: body, Status: model.ChatDone, CreatedAt: now},
		model.ChatMessage{ID: -2, Role: model.ChatAgent, Agent: p.agent, Status: model.ChatPending, CreatedAt: now},
	)
	a.refreshAssistantContent()
	p.vp.GotoBottom()
	return a, sendChatCmd(a.dbPath, store.AssistantChat, body)
}

// clearAssistant starts a new chat; it asks for a second press first.
func (a App) clearAssistant() (tea.Model, tea.Cmd) {
	p := &a.assistant
	if len(p.messages) == 0 {
		return a, nil
	}
	if _, busy := p.pendingReply(); busy {
		a.errorText = "The assistant is still replying; stop it with ctrl+x first."
		return a, nil
	}
	if !p.clearArmed {
		p.clearArmed = true
		return a, a.showToast("Press ctrl+n again to clear the chat and start over")
	}
	p.clearArmed = false
	return a, clearChatCmd(store.AssistantChat)
}

// assistantContent renders the assistant's conversation.
func (a App) assistantContent(width int) string {
	p := a.assistant
	if p.err != "" {
		return errorStyle.Render(wrapText("Couldn't load the chat: "+p.err, width))
	}
	if !p.loaded {
		return mutedStyle.Render("Loading…")
	}
	if len(p.messages) == 0 {
		lines := []string{brightStyle.Render("Ask anything"), ""}
		if p.agent == "" {
			lines = append(lines, errorStyle.Render(wrapText("No AI agent is available: install Claude Code or Codex, or enable one with the Agents screen.", width)))
			return strings.Join(lines, "\n")
		}
		lines = append(lines,
			mutedStyle.Render(wrapText("Chat with "+agent.Name(p.agent)+" about anything: your tasks and projects, ideas, code or writing. It can read your files and tasks to answer, but won't change files.", width)),
			"",
			faintStyle.Render(wrapText("Try: “What should I work on today?” or “Help me turn an idea into tasks.”", width)),
		)
		return strings.Join(lines, "\n")
	}
	return chatMessagesView(p.messages, width)
}

// assistantView is the panel drawn over the current screen.
func (a App) assistantView() string {
	p := a.assistant
	width, height := a.assistantGeometry()
	inner := max(width-4, 10)

	name := p.agent
	for i := len(p.messages) - 1; i >= 0; i-- {
		if p.messages[i].Agent != "" {
			name = p.messages[i].Agent
			break
		}
	}
	heading := headingStyle.Render("ASSISTANT")
	if name != "" {
		heading += mutedStyle.Render(" · " + agent.Name(name))
	}
	badge := mutedStyle.Render("read-only")
	if _, busy := p.pendingReply(); busy {
		badge = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("● replying")
	}
	head := padRight(heading, max(inner-lipgloss.Width(badge), 1)) + badge
	head = lipgloss.NewStyle().MaxWidth(inner).Render(head)

	visible := a.assistantViewportHeight()
	lines := strings.Split(p.vp.View(), "\n")
	if len(lines) > visible {
		lines = lines[:visible]
	}
	for len(lines) < visible {
		lines = append(lines, "")
	}
	rule := faintStyle.Render(strings.Repeat("─", inner))
	hints := hint(
		[2]string{"enter", "send"},
		[2]string{"alt+enter", "new line"},
		[2]string{"pgup/pgdn", "scroll"},
		[2]string{"ctrl+x", "stop"},
		[2]string{"ctrl+n", "new chat"},
		[2]string{"esc", "close"},
	)
	hints = lipgloss.NewStyle().MaxWidth(inner).Render(hints)
	body := head + "\n\n" + strings.Join(lines, "\n") + "\n" + rule + "\n" + p.input.View() + "\n" + hints
	return pane(width, height, true).Render(body)
}
