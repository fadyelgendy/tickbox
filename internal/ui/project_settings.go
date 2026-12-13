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
// must follow on its tasks. Creating a project uses it too, with a name
// field on top, so a new project gets its settings in one step.
type projectSettings struct {
	open       bool
	creating   bool // a new project: projectID is 0 and nameInput is shown
	projectID  int64
	name       string
	nameInput  textinput.Model
	source     textinput.Model
	access     model.AgentAccess
	session    model.AgentSession
	rules      textarea.Model
	field      settingsField
	confirming bool // asking whether to discard unsaved changes
	errorText  string
	browser    folderBrowser // choosing the source folder

	origSource  string
	origAccess  model.AgentAccess
	origSession model.AgentSession
	origRules   string
}

type settingsField int

const (
	settingsName settingsField = iota // only while creating a project
	settingsSource
	settingsAccess
	settingsSession
	settingsRules
	settingsFields
)

func newProjectSettings() projectSettings {
	source := newFormInput("~/code/my-project")
	rules := newFormTextarea("e.g. Run go test ./... before finishing. Never push to main.")
	rules.CharLimit = store.MaxAgentRules
	name := newFormInput("Project name")
	name.CharLimit = store.MaxProjectName
	return projectSettings{source: source, rules: rules, nameInput: name}
}

func (p projectSettings) dirty() bool {
	return strings.TrimSpace(p.source.Value()) != p.origSource || p.access != p.origAccess ||
		p.session != p.origSession || strings.TrimSpace(p.rules.Value()) != p.origRules ||
		strings.TrimSpace(p.nameInput.Value()) != ""
}

// firstField is the top field: the name while creating, else the source.
func (p projectSettings) firstField() settingsField {
	if p.creating {
		return settingsName
	}
	return settingsSource
}

func (p projectSettings) nextField() settingsField {
	if p.field+1 >= settingsFields {
		return p.firstField()
	}
	return p.field + 1
}

func (p projectSettings) prevField() settingsField {
	if p.field <= p.firstField() {
		return settingsFields - 1
	}
	return p.field - 1
}

func (p *projectSettings) focus(field settingsField) {
	p.field = field
	p.nameInput.Blur()
	p.source.Blur()
	p.rules.Blur()
	switch field {
	case settingsName:
		p.nameInput.Focus()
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
	created bool // a new project was made, even if err is set
	message string
	err     error
}

// openNewProject opens the settings dialog for a project that doesn't exist
// yet: its name, then the same agent settings as an existing project.
func (a App) openNewProject() (tea.Model, tea.Cmd) {
	s := newProjectSettings()
	s.open = true
	s.creating = true
	s.access = model.ParseAgentAccess("")
	s.origAccess = s.access
	s.session = model.ParseAgentSession("")
	s.origSession = s.session
	a.settings = s
	a.sizeProjectSettings()
	a.settings.focus(settingsName)
	a.errorText = ""
	return a, textinput.Blink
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
	s.session = model.ParseAgentSession(string(project.AgentSession))
	s.origSession = s.session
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
	a.settings.nameInput.SetWidth(max(inner-5, 8))
	a.settings.rules.SetWidth(max(inner-4, 8))
	a.settings.rules.SetHeight(a.settingsRulesHeight())
}

func (a App) settingsWidth() int      { return a.formWidth() }
func (a App) settingsInnerWidth() int { return max(a.settingsWidth()-8, 28) }

// settingsChrome is how many rows the dialog needs besides the rules text.
const settingsChrome = 30

// settingsRulesHeight gives the rules box what's left above the status bar
// once the rest of the dialog fits, keeping a row of backdrop above and
// below, between 3 and 10 lines.
func (a App) settingsRulesHeight() int {
	backdrop := a.height - 2 - 2*a.verticalMargin()
	chrome := a.settingsChromeRows()
	return clamp(backdrop-chrome-2, 2, 10)
}

// settingsTight reports whether the dialog drops its subject line and
// spacing to fit a short terminal.
func (a App) settingsTight() bool {
	backdrop := a.height - 2 - 2*a.verticalMargin()
	needed := settingsChrome
	if a.settings.creating {
		needed += settingsNameRows
	}
	return backdrop < needed+3+2
}

func (a App) settingsChromeRows() int {
	chrome := settingsChrome
	if a.settings.creating {
		chrome += settingsNameRows
	}
	if a.settingsTight() {
		if a.settings.creating {
			chrome -= settingsTightCreateRows
		} else {
			chrome -= settingsTightRows
		}
	}
	return chrome
}

// settingsTightRows is what the tight layout saves: the subject line and
// the blank lines between sections.
const settingsTightRows = 5

// settingsTightCreateRows also trims outer vertical padding and non-error
// helper captions when creating a project on a short terminal.
const settingsTightCreateRows = 10

// settingsNameRows is what the name field adds while creating a project.
const settingsNameRows = 6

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
		case settingsName:
			s.nameInput, cmd = s.nameInput.Update(msg)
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
		s.focus(s.nextField())
		return a, nil
	case key.Matches(keyMsg, a.keys.PrevField):
		s.focus(s.prevField())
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
	case s.field == settingsSession:
		switch keyMsg.String() {
		case "left", "right", "h", "l", "space", " ":
			if s.session == model.SessionSeparate {
				s.session = model.SessionSame
			} else {
				s.session = model.SessionSeparate
			}
		}
		return a, nil
	}
	var cmd tea.Cmd
	switch s.field {
	case settingsRules:
		s.rules, cmd = s.rules.Update(msg)
	case settingsName:
		s.nameInput, cmd = s.nameInput.Update(msg)
	default:
		s.source, cmd = s.source.Update(msg)
	}
	s.errorText = ""
	return a, cmd
}

func (a App) saveProjectSettings() (tea.Model, tea.Cmd) {
	s := a.settings
	var name string
	if s.creating {
		name = strings.Join(strings.Fields(s.nameInput.Value()), " ")
		problem := ""
		if name == "" {
			problem = "Project name can't be empty"
		}
		for _, project := range a.projects {
			if strings.EqualFold(project.Name, name) {
				problem = "A project named \"" + project.Name + "\" already exists"
			}
		}
		if problem != "" {
			a.settings.errorText = problem
			a.settings.focus(settingsName)
			return a, nil
		}
	}
	if _, err := store.CleanSourcePath(s.source.Value()); err != nil {
		a.settings.errorText = err.Error()
		a.settings.focus(settingsSource)
		return a, nil
	}
	source, rules, access, session := s.source.Value(), s.rules.Value(), s.access, s.session
	if s.creating {
		return a, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			project, err := currentStore.CreateProject(ctx, name)
			if err != nil {
				return projectSettingsSavedMsg{err: err}
			}
			if _, err := currentStore.UpdateProjectSettings(ctx, project.ID, source, rules, access, session); err != nil {
				return projectSettingsSavedMsg{id: project.ID, created: true, err: err}
			}
			return projectSettingsSavedMsg{id: project.ID, created: true, message: "✓ Created project " + project.Name}
		}
	}
	id, name := s.projectID, s.name
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := currentStore.UpdateProjectSettings(ctx, id, source, rules, access, session); err != nil {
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

	title, subjectText := "Agent settings", s.name
	if s.creating {
		title, subjectText = "New project", "Name it; agent settings are optional"
	}
	heading := brightStyle.Render(title)
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate(subjectText, inner))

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
	nameHelp := faintStyle.Render(truncate("Shown in the sidebar.", inner))
	if s.errorText != "" {
		if s.creating && s.field == settingsName {
			nameHelp = errorStyle.Render(truncate(s.errorText, inner))
		} else {
			sourceHelp = errorStyle.Render(truncate(s.errorText, inner))
		}
	}
	rulesHelp := faintStyle.Render(truncate("Instructions the agent must follow on this project's tasks.", inner))

	tight := a.settingsTight()
	gap := func() []string {
		if tight {
			return nil
		}
		return []string{""}
	}
	content := []string{header}
	if !tight {
		content = append(content, subject, "")
	}
	if s.creating {
		content = append(content,
			label("Name", s.field == settingsName),
			box(s.field == settingsName).Render(s.nameInput.View()),
		)
		if !tight || (s.errorText != "" && s.field == settingsName) {
			content = append(content, nameHelp)
		}
		content = append(content, gap()...)
	}
	content = append(content,
		label("Source location", s.field == settingsSource),
		box(s.field == settingsSource).Render(s.source.View()),
		sourceHelp,
	)
	content = append(content, gap()...)
	content = append(content,
		label("Agent access", s.field == settingsAccess),
		box(s.field == settingsAccess).Render(a.accessChoice(s.access, s.field == settingsAccess, inner-5)),
		accessHelp(s.access, inner),
	)
	content = append(content, gap()...)
	content = append(content,
		label("Agent session", s.field == settingsSession),
		box(s.field == settingsSession).Render(a.sessionChoice(s.session, s.field == settingsSession, inner-5)),
	)
	content = append(content, sessionHelp(s.session, inner)...)
	content = append(content, gap()...)
	content = append(content,
		label("Agent rules", s.field == settingsRules),
		box(s.field == settingsRules).Render(s.rules.View()),
	)
	if !(tight && s.creating) {
		content = append(content, rulesHelp)
	}
	if s.confirming {
		content = append(content, confirmBox("Discard unsaved changes?  y yes  n no", inner))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, content...)
	padY := 1
	if tight && s.creating {
		padY = 0
	}
	modal := lipgloss.NewStyle().Padding(padY, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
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

// infoStyle is for informational notices, in the palette's info colour.
func infoStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(colorPalette.Info))
}

// sessionChoice draws the two session modes with the chosen one marked;
// ←/→ or space switches while the field is focused.
func (a App) sessionChoice(session model.AgentSession, focused bool, width int) string {
	option := func(name string, on bool) string {
		if on {
			return brightStyle.Render("● " + name)
		}
		return mutedStyle.Render("○ " + name)
	}
	choice := option("Separate session (default)", session == model.SessionSeparate) + "   " + option("Same session", session == model.SessionSame)
	if focused {
		arrows := accentStyle.Render("‹ ›")
		return padRight(choice, max(width-3, lipgloss.Width(choice)+1)) + arrows
	}
	return choice
}

// sessionHelp describes the functionality of both session modes and notifies
// the user that separate session is the default.
func sessionHelp(session model.AgentSession, width int) []string {
	sepStyle, sameStyle := faintStyle, faintStyle
	if session == model.SessionSeparate {
		sepStyle = infoStyle()
	} else {
		sameStyle = mutedStyle
	}
	return []string{
		sepStyle.Render(truncate("Separate: new session per task; avoids context poisoning.", width)),
		sameStyle.Render(truncate("Same: shares one session across tasks to keep context.", width)),
	}
}
