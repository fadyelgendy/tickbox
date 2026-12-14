package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// answerForm answers a question an agent is waiting on: pick one of its
// choices, or type an answer. It lives in the agent dialog, which opens on
// it when the task's agent needs the user.
type answerForm struct {
	question model.AgentQuestion
	// cursor is the selected choice; len(choices) is the text row.
	cursor int
	input  textinput.Model
}

func newAnswerForm(q model.AgentQuestion) *answerForm {
	input := textinput.New()
	input.Prompt = ""
	input.Placeholder = "type your answer…"
	if len(q.Choices()) > 0 {
		input.Placeholder = "or type your own answer…"
	}
	input.CharLimit = 2000
	f := &answerForm{question: q, input: input}
	if len(q.Choices()) == 0 {
		f.input.Focus()
	}
	return f
}

func (f *answerForm) rows() int {
	n := len(f.question.Choices())
	if f.question.AllowText {
		n++
	}
	return n
}

func (f *answerForm) onText() bool {
	return f.question.AllowText && f.cursor == len(f.question.Choices())
}

func (f *answerForm) move(delta int) {
	f.cursor = clamp(f.cursor+delta, 0, max(f.rows()-1, 0))
	if f.onText() {
		f.input.Focus()
	} else {
		f.input.Blur()
	}
}

// answeredMsg reports an answer sent to a waiting agent.
type answeredMsg struct {
	name   string
	answer string
}

func answerQuestionCmd(q model.AgentQuestion, answer string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.AnswerQuestion(ctx, q.ID, answer); err != nil {
			return errorMsg{err}
		}
		name := "the agent"
		if q.Agent != "" {
			name = agent.Name(q.Agent)
		}
		return answeredMsg{name: name, answer: answer}
	}
}

func answeredToast(msg answeredMsg) string {
	return fmt.Sprintf("▶ Sent “%s” to %s", titleLine(msg.answer, 40), msg.name)
}

// updateAnswerForm handles keys while the agent dialog shows a question.
func (a App) updateAnswerForm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.agentDialog
	f := d.answer
	choices := f.question.Choices()
	send := func(answer string) (tea.Model, tea.Cmd) {
		if strings.TrimSpace(answer) == "" {
			return a, nil
		}
		q := f.question
		a.agentDialog = agentDialog{}
		return a, answerQuestionCmd(q, answer)
	}
	switch msg.String() {
	case "esc":
		a.agentDialog = agentDialog{}
		return a, nil
	case "ctrl+x":
		// Stop or manage the agent instead.
		if len(d.options) == 0 {
			return a, nil
		}
		d.answer = nil
		return a, nil
	case "up", "shift+tab":
		f.move(-1)
		return a, nil
	case "down", "tab":
		f.move(1)
		return a, nil
	case "enter":
		if f.onText() {
			return send(f.input.Value())
		}
		if f.cursor < len(choices) {
			return send(choices[f.cursor])
		}
		return a, nil
	}
	if !f.onText() {
		key := msg.String()
		switch {
		case key == "k":
			f.move(-1)
		case key == "j":
			f.move(1)
		case f.question.Kind == model.QuestionApproval && (key == "y" || key == "a"):
			return send(model.AnswerAllow)
		case f.question.Kind == model.QuestionApproval && (key == "n" || key == "d"):
			return send(model.AnswerDeny)
		case len(key) == 1 && key[0] >= '1' && key[0] <= '9' && int(key[0]-'1') < len(choices):
			return send(choices[key[0]-'1'])
		case f.question.AllowText && len(key) == 1:
			// Typing starts an answer of one's own.
			f.cursor = len(choices)
			f.input.Focus()
			var cmd tea.Cmd
			f.input, cmd = f.input.Update(msg)
			return a, cmd
		}
		return a, nil
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return a, cmd
}

// answerFormView draws the question inside the agent dialog.
func (a App) answerFormView() string {
	d := a.agentDialog
	f := d.answer
	q := f.question
	width := a.pickerWidth()
	inner := width - 8

	title := "Your agent needs an answer"
	if q.Kind == model.QuestionApproval {
		title = "Your agent needs approval"
	}
	if q.Agent != "" {
		title = strings.Replace(title, "Your agent", agent.Name(q.Agent), 1)
	}
	heading := lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("? " + title)
	cancel := mutedStyle.Render("esc to close")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate("“"+titleLine(d.task.Title, inner)+"”", inner))

	lines := []string{header, subject, "", brightStyle.Render(wrapText(q.Question, inner))}
	if detail := strings.TrimSpace(q.Detail); detail != "" {
		detailLines := strings.Split(wrapText(detail, inner-2), "\n")
		if len(detailLines) > 12 {
			detailLines = append(detailLines[:12], "…")
		}
		box := lipgloss.NewStyle().Foreground(c(colorPalette.Muted)).Render(strings.Join(detailLines, "\n"))
		lines = append(lines, "", box)
	}
	lines = append(lines, "")

	choices := q.Choices()
	for i, choice := range choices {
		selected := i == f.cursor
		prefix, nameStyle := "  ", textStyle
		if selected {
			prefix, nameStyle = cursorStyle.Render("› "), brightStyle
		}
		number := faintStyle.Render(fmt.Sprintf("%d ", i+1))
		if q.Kind == model.QuestionApproval {
			number = faintStyle.Render(map[string]string{model.AnswerAllow: "y ", model.AnswerDeny: "n "}[choice])
		}
		row := prefix + number + nameStyle.Render(truncate(choice, inner-6))
		row = padRight(row, inner)
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		lines = append(lines, row)
	}
	if q.AllowText {
		f.input.SetWidth(max(inner-6, 4))
		style := inputBoxStyle
		if f.onText() {
			style = inputFocusedBoxStyle
		}
		if len(choices) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, style.Width(inner).Render(accentStyle.Render("› ")+f.input.View()))
	}
	lines = append(lines, "", faintStyle.Render(truncate("The agent waits until you answer.", inner)))
	body := lipgloss.JoinVertical(lipgloss.Left, lines...)
	content := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(content), colorPalette.Surface)
}

// questionSection is shown in the task's detail while its agent waits for
// the user.
func questionSection(q model.AgentQuestion, width int) string {
	label := "? Needs your answer"
	if q.Kind == model.QuestionApproval {
		label = "? Needs your approval"
	}
	lines := []string{
		lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render(label),
		textStyle.Render(wrapText(q.Question, width)),
	}
	if choices := q.Choices(); len(choices) > 0 {
		lines = append(lines, mutedStyle.Render(wrapText(strings.Join(choices, " · "), width)))
	}
	lines = append(lines, keyStyle.Render("A")+mutedStyle.Render(" answer"))
	return strings.Join(lines, "\n")
}
