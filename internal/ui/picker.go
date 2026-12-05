package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// projectPicker is the "Move to project" modal opened with m.
type projectPicker struct {
	open   bool
	task   model.Task
	query  textinput.Model
	cursor int // index into the filtered matches
}

func newProjectPicker() projectPicker {
	query := textinput.New()
	query.Prompt = ""
	query.Placeholder = "type to filter…"
	query.CharLimit = 40
	return projectPicker{query: query}
}

func (a App) openPicker() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	if len(a.projects) < 2 {
		a.errorText = "No other projects — press tab, then n in the sidebar to add one"
		return a, nil
	}
	a.errorText = ""
	a.picker.open = true
	a.picker.task = *task
	a.picker.query.Reset()
	a.picker.query.Focus()
	// Start on the first project the task isn't already in.
	a.picker.cursor = 0
	for i, project := range a.pickerMatches() {
		if project.ID != task.ProjectID {
			a.picker.cursor = i
			break
		}
	}
	return a, textinput.Blink
}

func (a *App) closePicker() {
	a.picker.open = false
	a.picker.query.Blur()
	a.picker.query.Reset()
}

// pickerMatches returns the projects matching the filter, in sidebar order.
// The filter is a case-insensitive subsequence match, so "sdp" finds
// "Side project".
func (a App) pickerMatches() []model.Project {
	query := strings.ToLower(strings.TrimSpace(a.picker.query.Value()))
	if query == "" {
		return a.projects
	}
	out := make([]model.Project, 0, len(a.projects))
	for _, project := range a.projects {
		if subsequence(strings.ToLower(project.Name), query) {
			out = append(out, project)
		}
	}
	return out
}

func subsequence(text, query string) bool {
	runes := []rune(text)
	i := 0
	for _, r := range query {
		if r == ' ' {
			continue
		}
		for i < len(runes) && runes[i] != r {
			i++
		}
		if i == len(runes) {
			return false
		}
		i++
	}
	return true
}

func (a App) updatePicker(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	matches := a.pickerMatches()
	switch msg.String() {
	case "esc":
		a.closePicker()
		return a, nil
	case "up", "ctrl+p", "shift+tab":
		a.picker.cursor = clamp(a.picker.cursor-1, 0, max(len(matches)-1, 0))
		return a, nil
	case "down", "ctrl+n", "tab":
		a.picker.cursor = clamp(a.picker.cursor+1, 0, max(len(matches)-1, 0))
		return a, nil
	case "enter":
		if len(matches) == 0 {
			return a, nil
		}
		target := matches[clamp(a.picker.cursor, 0, len(matches)-1)]
		task := a.picker.task
		a.closePicker()
		if target.ID == task.ProjectID {
			return a, nil
		}
		return a.moveTaskTo(task, target)
	}
	var cmd tea.Cmd
	before := a.picker.query.Value()
	a.picker.query, cmd = a.picker.query.Update(msg)
	if a.picker.query.Value() != before {
		a.picker.cursor = 0
	}
	return a, cmd
}

func (a App) pickerWidth() int { return clamp(min(a.width-6, 52), 36, 52) }

// pickerRows is how many project rows to show: every project if they fit,
// otherwise as many as the terminal height allows (the list scrolls).
func (a App) pickerRows() int {
	limit := clamp(a.height-2-2*a.verticalMargin()-12, 3, 10)
	return clamp(len(a.projects), 1, limit)
}

func (a App) pickerView() string {
	width := a.pickerWidth()
	inner := width - 8 // border (2) + horizontal padding (6)
	task := a.picker.task

	heading := brightStyle.Render("Move to project")
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate("“"+titleLine(task.Title, inner)+"”", inner))

	query := a.picker.query
	query.SetWidth(max(inner-6, 4))
	search := inputFocusedBoxStyle.Width(inner).Render(accentStyle.Render("/ ") + query.View())

	matches := a.pickerMatches()
	rows := a.pickerRows()
	cursor := clamp(a.picker.cursor, 0, max(len(matches)-1, 0))
	offset := clamp(cursor-rows+1, 0, max(len(matches)-rows, 0))
	list := make([]string, 0, rows)
	for i := offset; i < min(offset+rows, len(matches)); i++ {
		project := matches[i]
		selected := i == cursor
		name := truncate(project.Name, inner-14)
		nameStyle := textStyle
		prefix := "  "
		if selected {
			prefix = cursorStyle.Render("› ")
			nameStyle = brightStyle
		}
		meta := mutedStyle.Render(fmt.Sprintf("%d", project.OpenCount))
		if project.ID == task.ProjectID {
			meta = mutedStyle.Render("current")
			if !selected {
				nameStyle = mutedStyle
			}
		}
		row := prefix + nameStyle.Render(name)
		row = padRight(row, inner-lipgloss.Width(meta)-1) + meta + " "
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		list = append(list, row)
	}
	if len(matches) == 0 {
		list = append(list, mutedStyle.Render("  No matching projects"))
	}
	for len(list) < rows {
		list = append(list, "")
	}
	position := faintStyle.Render(fmt.Sprintf("%d/%d", min(cursor+1, len(matches)), len(matches)))
	if len(matches) == 0 {
		position = ""
	}

	body := lipgloss.JoinVertical(lipgloss.Left,
		header,
		subject,
		"",
		search,
		"",
		strings.Join(list, "\n"),
		padLeft(position, inner),
	)
	content := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(content), colorPalette.Surface)
}
