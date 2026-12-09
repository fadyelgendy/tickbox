package ui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// projectSettings is the dialog for a project's agent settings: where its
// source code lives, how much agents may do unasked, and the rules they
// must follow on its tasks.
type projectSettings struct {
	open       bool
	projectID  int64
	name       string
	source     textinput.Model
	access     model.AgentAccess
	rules      textarea.Model
	field      settingsField
	confirming bool // asking whether to discard unsaved changes
	errorText  string
	browser    folderBrowser // choosing the source folder

	origSource string
	origAccess model.AgentAccess
	origRules  string
}

type settingsField int

const (
	settingsSource settingsField = iota
	settingsAccess
	settingsRules
	settingsFields
)

func newProjectSettings() projectSettings {
	source := newFormInput("~/code/my-project")
	rules := newFormTextarea("e.g. Run go test ./... before finishing. Never push to main.")
	rules.CharLimit = store.MaxAgentRules
	return projectSettings{source: source, rules: rules}
}

func (p projectSettings) dirty() bool {
	return strings.TrimSpace(p.source.Value()) != p.origSource || p.access != p.origAccess ||
		strings.TrimSpace(p.rules.Value()) != p.origRules
}

func (p *projectSettings) focus(field settingsField) {
	p.field = field
	p.source.Blur()
	p.rules.Blur()
	switch field {
	case settingsSource:
		p.source.Focus()
	case settingsRules:
		p.rules.Focus()
	}
}

// projectSettingsSavedMsg reports saved settings; the dialog stays open on
// error so nothing typed is lost.
type projectSettingsSavedMsg struct {
	id      int64
	message string
	err     error
}

func (a App) openProjectSettings() (tea.Model, tea.Cmd) {
	project, ok := a.selectedProject()
	if !ok {
		return a, nil
	}
	s := newProjectSettings()
	s.open = true
	s.projectID = project.ID
	s.name = project.Name
	s.origSource, s.origRules = project.SourcePath, project.AgentRules
	s.access = model.ParseAgentAccess(string(project.AgentAccess))
	s.origAccess = s.access
	s.source.SetValue(project.SourcePath)
	s.source.CursorEnd()
	s.rules.SetValue(project.AgentRules)
	a.settings = s
	a.sizeProjectSettings()
	a.settings.focus(settingsSource)
	a.errorText = ""
	return a, textinput.Blink
}

func (a *App) sizeProjectSettings() {
	inner := a.settingsInnerWidth()
	a.settings.source.SetWidth(max(inner-5, 8))
	a.settings.rules.SetWidth(max(inner-4, 8))
	a.settings.rules.SetHeight(a.settingsRulesHeight())
}

func (a App) settingsWidth() int      { return a.formWidth() }
func (a App) settingsInnerWidth() int { return max(a.settingsWidth()-8, 28) }

// settingsChrome is how many rows the dialog needs besides the rules text.
const settingsChrome = 21

// settingsRulesHeight gives the rules box what's left above the status bar
// once the rest of the dialog fits, keeping a row of backdrop above and
// below, between 3 and 10 lines.
func (a App) settingsRulesHeight() int {
	backdrop := a.height - 2 - 2*a.verticalMargin()
	return clamp(backdrop-settingsChrome-2, 3, 10)
}

func (a App) updateProjectSettings(msg tea.Msg) (tea.Model, tea.Cmd) {
	if a.settings.browser.open {
		return a.updateFolderBrowser(msg)
	}
	s := &a.settings
	keyMsg, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		// Pasted text goes to the focused field.
		if _, isPaste := msg.(tea.PasteMsg); !isPaste {
			return a, nil
		}
		var cmd tea.Cmd
		switch s.field {
		case settingsRules:
			s.rules, cmd = s.rules.Update(msg)
		case settingsSource:
			s.source, cmd = s.source.Update(msg)
		}
		return a, cmd
	}
	if keyMsg.String() == "ctrl+c" {
		return a, tea.Quit
	}
	if s.confirming {
		switch {
		case key.Matches(keyMsg, a.keys.ConfirmYes):
			a.settings = projectSettings{}
		case key.Matches(keyMsg, a.keys.ConfirmNo, a.keys.Cancel):
			s.confirming = false
		}
		return a, nil
	}
	switch {
	case key.Matches(keyMsg, a.keys.Save):
		return a.saveProjectSettings()
	case key.Matches(keyMsg, a.keys.Cancel):
		if s.dirty() {
			s.confirming = true
			return a, nil
		}
		a.settings = projectSettings{}
		return a, nil
	case key.Matches(keyMsg, a.keys.NextField):
		s.focus((s.field + 1) % settingsFields)
		return a, nil
	case key.Matches(keyMsg, a.keys.PrevField):
		s.focus((s.field + settingsFields - 1) % settingsFields)
		return a, nil
	case s.field != settingsRules && keyMsg.String() == "enter":
		s.focus(s.field + 1)
		return a, nil
	case s.field == settingsSource && keyMsg.String() == "ctrl+o":
		s.browser = newFolderBrowser(s.source.Value())
		return a, nil
	case s.field == settingsAccess:
		switch keyMsg.String() {
		case "left", "right", "h", "l", "space", " ":
			if s.access == model.AccessFull {
				s.access = model.AccessGuarded
			} else {
				s.access = model.AccessFull
			}
		}
		return a, nil
	}
	var cmd tea.Cmd
	if s.field == settingsRules {
		s.rules, cmd = s.rules.Update(msg)
	} else {
		s.source, cmd = s.source.Update(msg)
	}
	s.errorText = ""
	return a, cmd
}

func (a App) saveProjectSettings() (tea.Model, tea.Cmd) {
	s := a.settings
	if _, err := store.CleanSourcePath(s.source.Value()); err != nil {
		a.settings.errorText = err.Error()
		a.settings.focus(settingsSource)
		return a, nil
	}
	id, name, source, rules, access := s.projectID, s.name, s.source.Value(), s.rules.Value(), s.access
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := currentStore.UpdateProjectSettings(ctx, id, source, rules, access); err != nil {
			return projectSettingsSavedMsg{id: id, err: err}
		}
		return projectSettingsSavedMsg{id: id, message: "✓ Saved agent settings for " + name}
	}
}

func (a App) projectSettingsView() string {
	s := a.settings
	if s.confirming {
		// Make room for the confirmation box.
		s.rules.SetHeight(max(s.rules.Height()-3, 1))
	}
	width := a.settingsWidth()
	inner := a.settingsInnerWidth()

	heading := brightStyle.Render("Agent settings")
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate(s.name, inner))

	label := func(name string, focused bool) string {
		name = strings.ToUpper(name)
		if focused {
			return inputFocusedLabelStyle.Render("› " + name)
		}
		return inputLabelStyle.Render(name)
	}
	box := func(focused bool) lipgloss.Style {
		if focused {
			return inputFocusedBoxStyle.Width(inner)
		}
		return inputBoxStyle.Width(inner)
	}

	sourceHelp := faintStyle.Render(truncate("Folder the agent works in. ", inner)) + keyStyle.Render("ctrl+o") + faintStyle.Render(" to browse")
	if s.errorText != "" {
		sourceHelp = errorStyle.Render(truncate(s.errorText, inner))
	}
	rulesHelp := faintStyle.Render(truncate("Instructions the agent must follow on this project's tasks.", inner))

	content := []string{
		header,
		subject,
		"",
		label("Source location", s.field == settingsSource),
		box(s.field == settingsSource).Render(s.source.View()),
		sourceHelp,
		"",
		label("Agent access", s.field == settingsAccess),
		box(s.field == settingsAccess).Render(a.accessChoice(s.access, s.field == settingsAccess, inner-5)),
		accessHelp(s.access, inner),
		"",
		label("Agent rules", s.field == settingsRules),
		box(s.field == settingsRules).Render(s.rules.View()),
		rulesHelp,
	}
	if s.confirming {
		content = append(content, confirmBox("Discard unsaved changes?  y yes  n no", inner))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, content...)
	modal := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(modal), colorPalette.Surface)
}

// accessChoice draws the two access levels with the chosen one marked;
// ←/→ or space switches while the field is focused.
func (a App) accessChoice(access model.AgentAccess, focused bool, width int) string {
	option := func(name string, on bool) string {
		if on {
			return brightStyle.Render("● " + name)
		}
		return mutedStyle.Render("○ " + name)
	}
	choice := option("Full access", access == model.AccessFull) + "   " + option("Guarded", access == model.AccessGuarded)
	if focused {
		arrows := accentStyle.Render("‹ ›")
		return padRight(choice, max(width-3, lipgloss.Width(choice)+1)) + arrows
	}
	return choice
}

// accessHelp explains the chosen access level; full access is a warning.
func accessHelp(access model.AgentAccess, width int) string {
	if access == model.AccessGuarded {
		return faintStyle.Render(truncate("Agents work on their own, but risky actions are blocked.", width))
	}
	return warningStyle().Render(truncate("⚠ No prompts or sandbox: agents can run any command.", width))
}

// warningStyle is for cautions, in the palette's current amber.
func warningStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(colorPalette.Medium))
}
