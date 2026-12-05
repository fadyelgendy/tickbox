package ui

import (
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(value) <= width {
		return value
	}
	if width == 1 {
		return "…"
	}
	runes := []rune(value)
	return string(runes[:width-1]) + "…"
}

func padRight(value string, width int) string {
	missing := width - lipgloss.Width(value)
	if missing <= 0 {
		return value
	}
	return value + strings.Repeat(" ", missing)
}

func padLeft(value string, width int) string {
	missing := width - lipgloss.Width(value)
	if missing <= 0 {
		return value
	}
	return strings.Repeat(" ", missing) + value
}

func dueLabel(t *time.Time, now time.Time) string {
	if t == nil {
		return ""
	}
	local := t.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	target := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	days := int(target.Sub(today).Hours() / 24)
	if days == 0 {
		return "Today"
	}
	if days == 1 {
		return "Tomorrow"
	}
	if days == -1 {
		return "Yesterday"
	}
	return local.Format("Jan 2")
}

func isOverdue(t *time.Time, status model.Status, now time.Time) bool {
	if t == nil || status == model.StatusDone {
		return false
	}
	local := t.Local()
	end := time.Date(local.Year(), local.Month(), local.Day(), 23, 59, 59, 999999999, local.Location())
	return end.Before(now)
}

func localDue(t *time.Time) string {
	if t == nil {
		return "none"
	}
	return t.Local().Format("Mon, Jan 2 · 15:04")
}

func priorityMarker(priority model.Priority) string {
	switch priority {
	case model.PriorityLow:
		return "!"
	case model.PriorityMedium:
		return "!!"
	case model.PriorityHigh:
		return "!!!"
	default:
		return "·"
	}
}

func priorityLabel(priority model.Priority) string {
	switch priority {
	case model.PriorityLow:
		return "! Low"
	case model.PriorityMedium:
		return "!! Medium"
	case model.PriorityHigh:
		return "!!! High"
	default:
		return "· None"
	}
}

func statusLabel(status model.Status) string {
	switch status {
	case model.StatusInProgress:
		return "● In progress"
	case model.StatusDone:
		return "● Done"
	default:
		return "● Todo"
	}
}

func statusVerb(status model.Status) string {
	if status == model.StatusDone {
		return "Marked todo"
	}
	return "Marked done"
}

func checkbox(done bool) string {
	if done {
		return "[x]"
	}
	return "[ ]"
}

func parseCheckboxLines(notes string) ([]model.Subtask, string) {
	lines := strings.Split(notes, "\n")
	var subs []model.Subtask
	var remaining []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "- [ ] ") {
			subs = append(subs, model.Subtask{Title: strings.TrimSpace(trimmed[6:])})
			continue
		}
		if strings.HasPrefix(lower, "- [x] ") {
			subs = append(subs, model.Subtask{Title: strings.TrimSpace(trimmed[6:]), Done: true})
			continue
		}
		remaining = append(remaining, line)
	}
	if len(remaining) == 0 {
		remaining = []string{""}
	}
	return subs, strings.Join(remaining, "\n")
}

func firstTag(tags []model.Tag) (model.Tag, bool) {
	if len(tags) == 0 {
		return model.Tag{}, false
	}
	return tags[0], true
}

func projectIndexByName(projects []model.Project, name string) int {
	for i, project := range projects {
		if strings.EqualFold(project.Name, name) {
			return i
		}
	}
	return -1
}

func projectIndexByID(projects []model.Project, id int64) int {
	for i, project := range projects {
		if project.ID == id {
			return i
		}
	}
	return 0
}

func clamp(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func titleLine(title string, width int) string {
	return truncate(strings.ReplaceAll(title, "\n", " "), width)
}
