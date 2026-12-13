package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// listSkills finds the agent skills available in a project folder; replaced
// in tests so they don't read the real home folder.
var listSkills = agent.Skills

// skillPicker is a filterable checklist of agent skills for a task, opened
// from the task form's Skills field and the Assign an agent dialog.
type skillPicker struct {
	open      bool
	available []agent.Skill
	selected  []string
	query     textinput.Model
	cursor    int
}

func newSkillPicker(projectDir string, selected []string) skillPicker {
	query := textinput.New()
	query.Prompt = ""
	query.Placeholder = "type to filter, or a skill name…"
	query.CharLimit = 80
	query.Focus()
	return skillPicker{
		open:      true,
		available: listSkills(projectDir),
		selected:  append([]string(nil), model.NormalizeSkills(selected)...),
		query:     query,
	}
}

// matches lists the skills matching the filter: picked skills that aren't
// installed first, so they can be unpicked, then the installed ones.
func (p skillPicker) matches() []agent.Skill {
	query := strings.ToLower(strings.TrimLeft(strings.TrimSpace(p.query.Value()), "/$"))
	var all []agent.Skill
	for _, name := range p.selected {
		if _, ok := agent.FindSkill(p.available, name); !ok {
			all = append(all, agent.Skill{Name: name, Description: "not found among installed skills"})
		}
	}
	all = append(all, p.available...)
	if query == "" {
		return all
	}
	var out []agent.Skill
	for _, s := range all {
		if subsequence(strings.ToLower(s.Name), query) || strings.Contains(strings.ToLower(s.Description), query) {
			out = append(out, s)
		}
	}
	return out
}

func (p skillPicker) isSelected(name string) bool {
	for _, s := range p.selected {
		if strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

func (p *skillPicker) toggle(name string) {
	for i, s := range p.selected {
		if strings.EqualFold(s, name) {
			p.selected = append(p.selected[:i:i], p.selected[i+1:]...)
			return
		}
	}
	p.selected = append(p.selected, name)
}

// update handles a key. It reports whether the picker closed.
func (p *skillPicker) update(msg tea.KeyPressMsg) (bool, tea.Cmd) {
	matches := p.matches()
	switch msg.String() {
	case "esc", "ctrl+s", "tab", "shift+tab":
		p.open = false
		p.query.Blur()
		return true, nil
	case "up", "ctrl+p":
		p.cursor = clamp(p.cursor-1, 0, max(len(matches)-1, 0))
		return false, nil
	case "down", "ctrl+n":
		p.cursor = clamp(p.cursor+1, 0, max(len(matches)-1, 0))
		return false, nil
	case "enter", "space":
		if len(matches) > 0 {
			p.toggle(matches[clamp(p.cursor, 0, len(matches)-1)].Name)
			return false, nil
		}
		// Not installed where tickbox looks: add it by the typed name.
		if names := model.NormalizeSkills([]string{p.query.Value()}); len(names) == 1 {
			p.toggle(names[0])
			p.query.Reset()
			p.cursor = 0
		}
		return false, nil
	case "ctrl+u":
		p.selected = nil
		return false, nil
	}
	before := p.query.Value()
	var cmd tea.Cmd
	p.query, cmd = p.query.Update(msg)
	if p.query.Value() != before {
		p.cursor = 0
	}
	return false, cmd
}

// view draws the picker as a modal titled heading, about subject.
func (p skillPicker) view(a App, heading, subject string) string {
	width := clamp(min(a.width-6, 64), 36, 64)
	inner := width - 8
	cancel := mutedStyle.Render("esc done")
	title := brightStyle.Render(heading)
	header := title + strings.Repeat(" ", max(inner-lipgloss.Width(title)-lipgloss.Width(cancel), 1)) + cancel
	subjectLine := mutedStyle.Render(truncate("“"+titleLine(subject, inner)+"”", inner))

	query := p.query
	query.SetWidth(max(inner-6, 4))
	search := inputFocusedBoxStyle.Width(inner).Render(accentStyle.Render("/ ") + query.View())

	matches := p.matches()
	rows := clamp(a.height-2-2*a.verticalMargin()-16, 3, 12)
	cursor := clamp(p.cursor, 0, max(len(matches)-1, 0))
	offset := clamp(cursor-rows+1, 0, max(len(matches)-rows, 0))
	list := make([]string, 0, rows)
	for i := offset; i < min(offset+rows, len(matches)); i++ {
		s := matches[i]
		selected := i == cursor
		prefix := "  "
		nameStyle := textStyle
		if selected {
			prefix, nameStyle = cursorStyle.Render("› "), brightStyle
		}
		box := mutedStyle.Render("[ ] ")
		if p.isSelected(s.Name) {
			box = accentStyle.Render("[x] ")
		}
		name := truncate(s.Name, max(inner/2-2, 8))
		row := prefix + box + nameStyle.Render(name)
		meta := s.Description
		if s.Scope == "project" {
			meta = "project · " + meta
		}
		if room := inner - lipgloss.Width(row) - 3; room > 6 && meta != "" {
			row += "  " + mutedStyle.Render(truncate(strings.Join(strings.Fields(meta), " "), room))
		}
		row = padRight(row, inner)
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		list = append(list, row)
	}
	if len(matches) == 0 {
		msg := "  No installed skills"
		if strings.TrimSpace(p.query.Value()) != "" {
			msg = "  No match · enter adds “" + truncate(strings.TrimSpace(p.query.Value()), inner-24) + "”"
		}
		list = append(list, mutedStyle.Render(msg))
	}
	for len(list) < rows {
		list = append(list, "")
	}
	picked := faintStyle.Render("None picked")
	if len(p.selected) > 0 {
		picked = accentStyle.Render(truncate(fmt.Sprintf("%d picked: %s", len(p.selected), strings.Join(p.selected, ", ")), inner))
	}
	keys := faintStyle.Render(truncate("enter/space toggle · ctrl+u clear · esc done", inner))
	body := lipgloss.JoinVertical(lipgloss.Left, header, subjectLine, "", search, "", strings.Join(list, "\n"), "", picked, keys)
	content := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(content), colorPalette.Surface)
}

// skillsText shows a task's skills in one line, or "" for none.
func skillsText(skills []string) string {
	return strings.Join(skills, ", ")
}
