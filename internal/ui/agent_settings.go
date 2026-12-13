package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// agentSettings is the dialog for one agent's settings: whether it is
// offered at all, its executable, model, reasoning effort, extra CLI flags
// and default instructions.
type agentSettings struct {
	open   bool
	kind   agent.Kind
	enable bool
	binary textinput.Model
	model  textinput.Model
	effort int // index into agentEfforts
	extra  textinput.Model
	rules  textarea.Model

	field      agentSettingsField
	confirming bool
	errorText  string

	orig model.AgentSettings
}

type agentSettingsField int

const (
	agentFieldEnabled agentSettingsField = iota
	agentFieldBinary
	agentFieldModel
	agentFieldEffort
	agentFieldExtra
	agentFieldRules
	agentFieldCount
)

// agentEfforts are the reasoning levels offered; empty is the CLI default.
var agentEfforts = []struct {
	value string
	label string
}{
	{"", "CLI default"},
	{"low", "Low"},
	{"medium", "Medium"},
	{"high", "High"},
	{"xhigh", "Extra high"},
	{"max", "Max"},
}

// agentSettingsSavedMsg reports a saved or reset agent configuration.
type agentSettingsSavedMsg struct {
	message string
	err     error
}

func newAgentSettings(kind agent.Kind, cfg model.AgentSettings) agentSettings {
	binary := newFormInput("auto-detect on PATH")
	binary.CharLimit = 500
	modelInput := newFormInput("CLI default")
	modelInput.CharLimit = store.MaxAgentModel
	extra := newFormInput("--max-budget-usd 5")
	extra.CharLimit = store.MaxAgentExtraArgs
	rules := newFormTextarea("Optional instructions for every task this agent works on…")
	rules.CharLimit = store.MaxAgentRules
	s := agentSettings{
		open:   true,
		kind:   kind,
		enable: cfg.Enabled,
		binary: binary,
		model:  modelInput,
		extra:  extra,
		rules:  rules,
		orig:   cfg,
	}
	s.binary.SetValue(cfg.BinaryPath)
	s.model.SetValue(cfg.Model)
	s.extra.SetValue(cfg.ExtraArgs)
	s.rules.SetValue(cfg.Instructions)
	for i := range agentEfforts {
		if agentEfforts[i].value == cfg.Effort {
			s.effort = i
			break
		}
	}
	s.focus(agentFieldEnabled)
	return s
}

func (s *agentSettings) dirty() bool {
	return s.enable != s.orig.Enabled ||
		strings.TrimSpace(s.binary.Value()) != s.orig.BinaryPath ||
		strings.TrimSpace(s.model.Value()) != s.orig.Model ||
		agentEfforts[s.effort].value != s.orig.Effort ||
		strings.TrimSpace(s.extra.Value()) != s.orig.ExtraArgs ||
		strings.TrimSpace(s.rules.Value()) != s.orig.Instructions
}

func (s *agentSettings) focus(field agentSettingsField) {
	s.field = field
	focusToggle(&s.binary, field == agentFieldBinary)
	focusToggle(&s.model, field == agentFieldModel)
	focusToggle(&s.extra, field == agentFieldExtra)
	if field == agentFieldRules {
		s.rules.Focus()
	} else {
		s.rules.Blur()
	}
}

func (s *agentSettings) nextField() agentSettingsField {
	if s.field+1 >= agentFieldCount {
		return agentFieldEnabled
	}
	return s.field + 1
}

func (s *agentSettings) prevField() agentSettingsField {
	if s.field <= agentFieldEnabled {
		return agentFieldCount - 1
	}
	return s.field - 1
}

// openAgentSettingsDialog opens the settings dialog for an agent, loading
// its stored configuration (or the defaults).
func (a App) openAgentSettingsDialog(kind agent.Kind) (tea.Model, tea.Cmd) {
	cfg := model.DefaultAgentSettings(kind.ID)
	if currentStore != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if stored, err := currentStore.AgentSettings(ctx, kind.ID); err == nil {
			cfg = stored
		}
	}
	a.agentCfg = newAgentSettings(kind, cfg)
	a.sizeAgentSettings()
	a.errorText = ""
	return a, textinput.Blink
}

func (a *App) sizeAgentSettings() {
	inner := a.settingsInnerWidth()
	s := &a.agentCfg
	s.binary.SetWidth(max(inner-5, 8))
	s.model.SetWidth(max(inner-5, 8))
	s.extra.SetWidth(max(inner-5, 8))
	s.rules.SetWidth(max(inner-4, 8))
	s.rules.SetHeight(a.agentSettingsRulesHeight())
}

// agentSettingsRulesHeight gives the instructions box whatever room is left
// once the other fields, their labels and the hint fit.
func (a App) agentSettingsRulesHeight() int {
	backdrop := a.height - 2 - 2*a.verticalMargin()
	if backdrop < 26 {
		return 3 // the one-line-per-field layout
	}
	roomy := backdrop >= 42
	spaced := backdrop >= 32
	boxed := backdrop >= 28
	showHelp := backdrop >= 32
	rows := 1 // header
	if roomy {
		rows += 2 // subject + blank
	}
	perField := 3 // label + input + its bottom border
	if boxed {
		perField = 4
	}
	if showHelp {
		perField++
	}
	rows += 5 * perField
	if spaced {
		rows += 5
	}
	rows += 2 // hint + instructions label
	if showHelp {
		rows++
	}
	if a.agentCfg.confirming {
		rows += 3
	}
	height := backdrop - rows - 6
	if boxed {
		height -= 2
	} else {
		height -= 1
	}
	return clamp(height, 1, 10)
}

func (a App) updateAgentSettings(msg tea.Msg) (tea.Model, tea.Cmd) {
	s := &a.agentCfg
	keyMsg, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		if _, isPaste := msg.(tea.PasteMsg); !isPaste {
			return a, nil
		}
		var cmd tea.Cmd
		switch s.field {
		case agentFieldRules:
			s.rules, cmd = s.rules.Update(msg)
		case agentFieldBinary:
			s.binary, cmd = s.binary.Update(msg)
		case agentFieldModel:
			s.model, cmd = s.model.Update(msg)
		case agentFieldExtra:
			s.extra, cmd = s.extra.Update(msg)
		}
		return a, cmd
	}
	if keyMsg.String() == "ctrl+c" {
		return a, tea.Quit
	}
	if s.confirming {
		switch {
		case key.Matches(keyMsg, a.keys.ConfirmYes):
			a.agentCfg = agentSettings{}
		case key.Matches(keyMsg, a.keys.ConfirmNo, a.keys.Cancel):
			s.confirming = false
		}
		return a, nil
	}
	switch {
	case key.Matches(keyMsg, a.keys.Save):
		return a.saveAgentSettings()
	case keyMsg.String() == "ctrl+r":
		return a.resetAgentSettings()
	case key.Matches(keyMsg, a.keys.Cancel):
		if s.dirty() {
			s.confirming = true
			return a, nil
		}
		a.agentCfg = agentSettings{}
		return a, nil
	case key.Matches(keyMsg, a.keys.NextField):
		s.focus(s.nextField())
		return a, nil
	case key.Matches(keyMsg, a.keys.PrevField):
		s.focus(s.prevField())
		return a, nil
	case s.field != agentFieldRules && keyMsg.String() == "enter":
		s.focus(s.nextField())
		return a, nil
	case s.field == agentFieldEnabled:
		switch keyMsg.String() {
		case "left", "right", "h", "l", "space", " ":
			s.enable = !s.enable
		}
		return a, nil
	case s.field == agentFieldEffort:
		switch keyMsg.String() {
		case "right", "l":
			s.effort = (s.effort + 1) % len(agentEfforts)
		case "left", "h":
			s.effort = ((s.effort - 1) + len(agentEfforts)) % len(agentEfforts)
		}
		return a, nil
	}
	var cmd tea.Cmd
	switch s.field {
	case agentFieldRules:
		s.rules, cmd = s.rules.Update(msg)
	case agentFieldBinary:
		s.binary, cmd = s.binary.Update(msg)
	case agentFieldModel:
		s.model, cmd = s.model.Update(msg)
	case agentFieldExtra:
		s.extra, cmd = s.extra.Update(msg)
	}
	s.errorText = ""
	return a, cmd
}

func (a App) saveAgentSettings() (tea.Model, tea.Cmd) {
	s := a.agentCfg
	cfg := model.AgentSettings{
		AgentID:      s.kind.ID,
		Enabled:      s.enable,
		BinaryPath:   s.binary.Value(),
		Model:        s.model.Value(),
		Effort:       agentEfforts[s.effort].value,
		ExtraArgs:    s.extra.Value(),
		Instructions: s.rules.Value(),
	}
	// Validate on the spot so the dialog stays open with the reason shown.
	if _, err := store.CleanBinaryPath(cfg.BinaryPath); err != nil {
		a.agentCfg.errorText = err.Error()
		a.agentCfg.focus(agentFieldBinary)
		return a, nil
	}
	if _, err := model.SplitCLIArgs(cfg.ExtraArgs); err != nil {
		a.agentCfg.errorText = err.Error()
		a.agentCfg.focus(agentFieldExtra)
		return a, nil
	}
	if len([]rune(strings.TrimSpace(cfg.Instructions))) > store.MaxAgentRules {
		a.agentCfg.errorText = fmt.Sprintf("Default instructions are longer than %d characters", store.MaxAgentRules)
		a.agentCfg.focus(agentFieldRules)
		return a, nil
	}
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := currentStore.UpdateAgentSettings(ctx, cfg); err != nil {
			return agentSettingsSavedMsg{err: err}
		}
		return agentSettingsSavedMsg{message: "✓ Saved " + agent.Name(cfg.AgentID) + " settings"}
	}
}

func (a App) resetAgentSettings() (tea.Model, tea.Cmd) {
	id := a.agentCfg.kind.ID
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.ResetAgentSettings(ctx, id); err != nil {
			return agentSettingsSavedMsg{err: err}
		}
		return agentSettingsSavedMsg{message: "✓ Reset " + agent.Name(id) + " settings to defaults"}
	}
}

func (a App) agentSettingsView() string {
	s := a.agentCfg
	if s.confirming {
		s.rules.SetHeight(max(s.rules.Height()-3, 1))
	}
	width := a.settingsWidth()
	inner := a.settingsInnerWidth()
	backdrop := a.height - 2 - 2*a.verticalMargin()
	// Roomy dialogs show a subject line, gaps and per-field help; short ones
	// drop them; very short ones put each field on a single line.
	inline := backdrop < 26
	roomy := backdrop >= 42
	spaced := backdrop >= 32
	boxed := backdrop >= 28
	showHelp := backdrop >= 32

	heading := brightStyle.Render(agent.Name(s.kind.ID) + " settings")
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate("Changes apply the next time "+s.kind.Name+" runs a task.", inner))

	label := func(name string, focused bool) string {
		name = strings.ToUpper(name)
		if focused {
			return inputFocusedLabelStyle.Render("› " + name)
		}
		return inputLabelStyle.Render(name)
	}
	fieldBox := func(focused bool) lipgloss.Style {
		if boxed {
			if focused {
				return inputFocusedBoxStyle.Width(inner)
			}
			return inputBoxStyle.Width(inner)
		}
		if focused {
			return inputFocusedBorderStyle.Width(inner)
		}
		return inputBorderStyle.Width(inner)
	}
	arrows := func(focused bool) string {
		if focused {
			return accentStyle.Render("‹ ›")
		}
		return mutedStyle.Render("‹ ›")
	}
	choice := func(on bool, name string) string {
		if on {
			return brightStyle.Render("● " + name)
		}
		return mutedStyle.Render("○ " + name)
	}

	bodyRoom := max(inner-7, 1)
	enableText := choice(s.enable, "Enabled") + "   " + choice(!s.enable, "Disabled")
	enableBody := padRight(enableText, bodyRoom) + arrows(s.field == agentFieldEnabled)
	enableHelp := faintStyle.Render(truncate("Offered in the task form and the assign-agent picker.", inner))
	if !s.enable {
		enableHelp = warningStyle().Render(truncate("⚠ Disabled: it can't be assigned or started until re-enabled.", inner))
	}

	binaryBody := padRight(truncate(s.binary.View(), bodyRoom), bodyRoom) + arrows(s.field == agentFieldBinary)
	detected := agentPath(s.kind)
	binaryHelp := faintStyle.Render(truncate("Executable to run. Leave blank to auto-detect "+s.kind.Binary+" on PATH.", inner))
	if detected != "" && strings.TrimSpace(s.binary.Value()) == "" {
		binaryHelp = faintStyle.Render(truncate("Auto-detected: "+shortenHome(detected), inner))
	}

	modelBody := padRight(truncate(s.model.Value(), bodyRoom), bodyRoom) + arrows(s.field == agentFieldModel)
	modelHelp := faintStyle.Render(truncate("Passed as "+map[bool]string{true: "--model", false: "-m"}[s.kind.ID == "claude"]+". Blank uses the CLI default.", inner))
	if s.model.Value() != "" {
		modelHelp = faintStyle.Render(truncate("Every run of "+s.kind.Name+" will use "+strings.TrimSpace(s.model.Value())+".", inner))
	}

	effortBody := padRight(truncate(agentEfforts[s.effort].label, bodyRoom), bodyRoom) + arrows(s.field == agentFieldEffort)
	effortHelp := faintStyle.Render(truncate("How hard the agent thinks. Blank uses the CLI default.", inner))

	extraBody := padRight(truncate(s.extra.Value(), bodyRoom), bodyRoom) + arrows(s.field == agentFieldExtra)
	extraHelp := faintStyle.Render(truncate("Extra CLI flags, space-separated. Quotes are supported.", inner))

	rulesHelp := faintStyle.Render(truncate("Instructions for this agent on every project. Project rules still apply.", inner))
	if s.errorText != "" {
		switch s.field {
		case agentFieldBinary:
			binaryHelp = errorStyle.Render(truncate(s.errorText, inner))
		case agentFieldExtra:
			extraHelp = errorStyle.Render(truncate(s.errorText, inner))
		case agentFieldRules:
			rulesHelp = errorStyle.Render(truncate(s.errorText, inner))
		default:
			enableHelp = errorStyle.Render(truncate(s.errorText, inner))
		}
	}

	hint := faintStyle.Render("ctrl+s save · ctrl+r reset · esc cancel")
	var content []string
	if inline {
		// One line per field: the label, then the value, with the focused
		// field marked. Only the instructions keep their own box.
		row := func(name, body string, focused bool) string {
			marker := "  "
			nameStyle := mutedStyle
			bodyStyle := textStyle
			if focused {
				marker, nameStyle, bodyStyle = "› ", brightStyle, brightStyle
			}
			nameText := nameStyle.Render(padRight(name, 12))
			room := max(inner-lipgloss.Width(nameText)-2, 4)
			return marker + nameText + bodyStyle.Render(truncate(strings.TrimSpace(body), room))
		}
		enableShort := "● Enabled"
		if !s.enable {
			enableShort = "○ Disabled"
		}
		binaryShort := s.binary.Value()
		if strings.TrimSpace(binaryShort) == "" {
			binaryShort = "auto-detect"
		}
		modelShort := s.model.Value()
		if strings.TrimSpace(modelShort) == "" {
			modelShort = "CLI default"
		}
		extraShort := s.extra.Value()
		if strings.TrimSpace(extraShort) == "" {
			extraShort = "—"
		}
		content = []string{header}
		content = append(content,
			row("Enabled", enableShort, s.field == agentFieldEnabled),
			row("Binary", binaryShort, s.field == agentFieldBinary),
			row("Model", modelShort, s.field == agentFieldModel),
			row("Effort", agentEfforts[s.effort].label, s.field == agentFieldEffort),
			row("Flags", extraShort, s.field == agentFieldExtra),
			label("Default instructions", s.field == agentFieldRules),
			s.rules.View(),
		)
		if s.errorText != "" {
			content = append(content, errorStyle.Render(truncate(s.errorText, inner)))
		}
		content = append(content, hint)
	} else {
		gap := func() []string {
			if spaced {
				return []string{""}
			}
			return nil
		}
		block := func(name, body, help string, focused bool) []string {
			out := []string{label(name, focused), fieldBox(focused).Render(body)}
			if showHelp || (help != "" && s.errorText != "") {
				out = append(out, help)
			}
			return out
		}
		content = []string{header}
		if roomy {
			content = append(content, subject, "")
		}
		content = append(content, block("Enabled", enableBody, enableHelp, s.field == agentFieldEnabled)...)
		content = append(content, gap()...)
		content = append(content, block("Binary path", binaryBody, binaryHelp, s.field == agentFieldBinary)...)
		content = append(content, gap()...)
		content = append(content, block("Model", modelBody, modelHelp, s.field == agentFieldModel)...)
		content = append(content, gap()...)
		content = append(content, block("Reasoning effort", effortBody, effortHelp, s.field == agentFieldEffort)...)
		content = append(content, gap()...)
		content = append(content, block("Extra CLI flags", extraBody, extraHelp, s.field == agentFieldExtra)...)
		content = append(content, gap()...)
		content = append(content, block("Default instructions", s.rules.View(), rulesHelp, s.field == agentFieldRules)...)
		if s.confirming {
			content = append(content, confirmBox("Discard unsaved changes?  y yes  n no", inner))
		}
		content = append(content, hint)
	}
	body := lipgloss.JoinVertical(lipgloss.Left, content...)
	modal := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(modal), colorPalette.Surface)
}
