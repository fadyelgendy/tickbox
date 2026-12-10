package ui

import (
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// tagSuggestions lists existing tags the tags field could add: those not
// already typed, starting with the word being typed (all of them when the
// field is empty or ends with a space).
func (a App) tagSuggestions() []model.Tag {
	value := a.form.tags.Value()
	words := strings.Fields(value)
	partial := ""
	if len(words) > 0 && !strings.HasSuffix(value, " ") {
		partial = words[len(words)-1]
		words = words[:len(words)-1]
	}
	partial = strings.ToLower(strings.TrimPrefix(partial, "#"))
	used := make(map[string]bool, len(words))
	for _, word := range words {
		used[strings.ToLower(strings.TrimPrefix(word, "#"))] = true
	}
	var out []model.Tag
	for _, tag := range a.tags {
		name := strings.ToLower(tag.Name)
		if used[name] || name == partial || !strings.HasPrefix(name, partial) {
			continue
		}
		out = append(out, tag)
	}
	return out
}

// updateTagSuggestions handles ↑/↓ to pick a suggested tag and enter (or →
// at the end of the input) to add it. It reports whether it used the key.
func (a *App) updateTagSuggestions(msg tea.KeyPressMsg) bool {
	suggestions := a.tagSuggestions()
	if len(suggestions) == 0 {
		a.form.tagPick = 0
		return false
	}
	pick := clamp(a.form.tagPick, 0, len(suggestions)-1)
	atEnd := a.form.tags.Position() >= utf8.RuneCountInString(a.form.tags.Value())
	switch msg.String() {
	case "down", "ctrl+n":
		a.form.tagPick = (pick + 1) % len(suggestions)
		return true
	case "up", "ctrl+p":
		a.form.tagPick = (pick - 1 + len(suggestions)) % len(suggestions)
		return true
	case "enter":
		a.acceptTag(suggestions[pick])
		return true
	case "right":
		if !atEnd {
			return false
		}
		a.acceptTag(suggestions[pick])
		return true
	}
	a.form.tagPick = 0
	return false
}

// acceptTag replaces the word being typed with the tag.
func (a *App) acceptTag(tag model.Tag) {
	value := a.form.tags.Value()
	if !strings.HasSuffix(value, " ") && value != "" {
		if i := strings.LastIndex(value, " "); i >= 0 {
			value = value[:i+1]
		} else {
			value = ""
		}
	}
	a.form.tags.SetValue(value + "#" + tag.Name + " ")
	a.form.tags.CursorEnd()
	a.form.tagPick = 0
}

// tagSuggestionView renders the suggestions after the typed text, the
// picked one highlighted, within width cells.
func (a App) tagSuggestionView(suggestions []model.Tag, width int) string {
	if len(suggestions) == 0 || width < 4 {
		return ""
	}
	pick := clamp(a.form.tagPick, 0, len(suggestions)-1)
	// Rotate so the picked tag is always visible first.
	ordered := append(append([]model.Tag{}, suggestions[pick:]...), suggestions[:pick]...)
	parts := make([]string, 0, len(ordered))
	used := 0
	for i, tag := range ordered {
		text := "#" + tag.Name
		if used+lipgloss.Width(text)+2 > width {
			if i == 0 {
				parts = append(parts, tagColor(tag.Color).Bold(true).Underline(true).Render(truncate(text, width-2)))
			}
			parts = append(parts, mutedStyle.Render("…"))
			break
		}
		used += lipgloss.Width(text) + 1
		if i == 0 {
			parts = append(parts, tagColor(tag.Color).Bold(true).Underline(true).Render(text))
		} else {
			parts = append(parts, mutedStyle.Render(text))
		}
	}
	return strings.Join(parts, " ")
}
