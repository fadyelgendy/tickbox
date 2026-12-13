package ui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/openfile"
)

const (
	// Non-project items at the top of the sidebar; projects start at 0.
	sidebarHome   = -2
	sidebarAgents = -1

	// agentsMaxWidth keeps the Agents screen readable on wide terminals.
	agentsMaxWidth = 96
)

// Hooks for agent path lookup and opening webpages; replaced in tests.
var (
	agentPath = func(k agent.Kind) string { return k.Path() }
	openURL   = openfile.OpenURL
)

// isAgents reports whether the Agents screen is showing.
func (a App) isAgents() bool {
	return a.project == sidebarAgents && a.tagFilter == "" && a.query == ""
}

// installedAgentsCount reports how many supported agents are enabled and
// found, taking custom binary paths into account.
func installedAgentsCount() int {
	n := 0
	cfgs := agentConfigs()
	for _, kind := range agent.Kinds {
		if usableWith(kind, cfgs) {
			n++
		}
	}
	return n
}

func (a App) selectedAgent() (agent.Kind, bool) {
	if len(agent.Kinds) == 0 {
		return agent.Kind{}, false
	}
	i := clamp(a.agentCursor, 0, len(agent.Kinds)-1)
	return agent.Kinds[i], true
}

func (a App) openAgentInstall(kind agent.Kind) (tea.Model, tea.Cmd) {
	if kind.InstallURL == "" {
		a.errorText = "No installation page for " + kind.Name
		return a, nil
	}
	if err := openURL(kind.InstallURL); err != nil {
		a.errorText = "Couldn't open " + kind.Name + " installation page: " + err.Error()
		return a, nil
	}
	return a, a.showToast("↗ Opened " + kind.Name + " installation page")
}

// updateAgents handles keys while the Agents screen has focus.
func (a App) updateAgents(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, a.keys.Help):
		a.helpOpen = true
		return a, nil
	case msg.String() == "U" && a.upd.release != nil:
		a.upd.open = true
		return a, nil
	case msg.String() == "K":
		return a.openKanban(0)
	case key.Matches(msg, a.keys.NextPane, a.keys.PrevPane):
		a.focus = paneSidebar
		return a, nil
	case key.Matches(msg, a.keys.Filter):
		a.filtering, a.filterTag = true, false
		a.filter.SetValue(a.query)
		return a, a.filter.Focus()
	case key.Matches(msg, a.keys.TagFilter):
		a.filtering, a.filterTag = true, true
		a.filter.SetValue(a.tagFilter)
		return a, a.filter.Focus()
	case key.Matches(msg, a.keys.Report):
		return a.openReport()
	case key.Matches(msg, a.keys.Add):
		a.screen = screenForm
		a.form.loadNew(a.activeProjectName(), a.projects)
		a.form.setSize(a.formWidth(), a.height)
		return a, nil
	case key.Matches(msg, a.keys.NewProject):
		return a.openNewProject()
	case key.Matches(msg, a.keys.Undo):
		return a.undo()
	case key.Matches(msg, a.keys.Up):
		a.agentCursor = clamp(a.agentCursor-1, 0, max(len(agent.Kinds)-1, 0))
		return a, nil
	case key.Matches(msg, a.keys.Down):
		a.agentCursor = clamp(a.agentCursor+1, 0, max(len(agent.Kinds)-1, 0))
		return a, nil
	case key.Matches(msg, a.keys.Top):
		a.agentCursor = 0
		return a, nil
	case key.Matches(msg, a.keys.Bottom):
		a.agentCursor = max(len(agent.Kinds)-1, 0)
		return a, nil
	}
	switch msg.String() {
	case "enter", "i":
		kind, ok := a.selectedAgent()
		if !ok {
			return a, nil
		}
		if agentUsable(kind) {
			return a, a.showToast("✓ " + kind.Name + " is already installed (press o to open its webpage)")
		}
		return a.openAgentInstall(kind)
	case "s":
		if kind, ok := a.selectedAgent(); ok {
			return a.openAgentSettingsDialog(kind)
		}
		return a, nil
	case "o":
		if kind, ok := a.selectedAgent(); ok {
			return a.openAgentInstall(kind)
		}
		return a, nil
	case "r":
		return a, a.showToast(fmt.Sprintf("✓ %d of %d agents installed", installedAgentsCount(), len(agent.Kinds)))
	}
	return a, nil
}

// agentsView lists all available AI coding agents, flagging the ones already
// installed on this machine and offering an Install action for the rest.
func (a App) agentsView(width, height int) string {
	paneWidth, innerHeight := width-4, height-2
	innerWidth := min(paneWidth, agentsMaxWidth)
	indent := strings.Repeat(" ", max((paneWidth-innerWidth)/2, 0))

	installedTotal := installedAgentsCount()
	summaryText := fmt.Sprintf("%d/%d installed", installedTotal, len(agent.Kinds))
	summary := mutedStyle.Render(summaryText)
	if installedTotal == len(agent.Kinds) && len(agent.Kinds) > 0 {
		summary = lipgloss.NewStyle().Foreground(c(colorPalette.Low)).Bold(true).Render(summaryText)
	}
	cfgs := agentConfigs()
	title := headingStyle.Render("AGENTS")
	lines := []string{
		padRight(title, max(innerWidth-lipgloss.Width(summary), 0)) + summary,
		mutedStyle.Render(truncate("AI coding agents available in TickBox · s to manage an agent's settings.", innerWidth)),
		"",
	}

	// Use cards when they fit the pane height, or compact rows on short terminals.
	var cardLines []string
	for i, kind := range agent.Kinds {
		selected := a.focus == paneList && i == clamp(a.agentCursor, 0, max(len(agent.Kinds)-1, 0))
		installed := usableWith(kind, cfgs)
		path := binaryWith(kind, cfgs)
		card := renderAgentCard(kind, installed, path, selected, innerWidth, cfgOrDefault(cfgs, kind))
		cardLines = append(cardLines, strings.Split(card, "\n")...)
		if i < len(agent.Kinds)-1 {
			cardLines = append(cardLines, "")
		}
	}
	if len(lines)+len(cardLines) <= innerHeight {
		lines = append(lines, cardLines...)
	} else {
		for i, kind := range agent.Kinds {
			selected := a.focus == paneList && i == clamp(a.agentCursor, 0, max(len(agent.Kinds)-1, 0))
			lines = append(lines, renderCompactAgentRow(kind, usableWith(kind, cfgs), selected, innerWidth, cfgOrDefault(cfgs, kind)))
		}
	}

	if len(lines)+2 <= innerHeight {
		if len(lines)+4 <= innerHeight {
			notice := infoStyle().Render(truncate("ⓘ Separate session is default: each task gets a new session to avoid context poisoning.", innerWidth))
			lines = append(lines, "", notice)
		}
		tip := mutedStyle.Render("Assign an installed agent with ") +
			keyStyle.Render("A") +
			mutedStyle.Render(" or in the task form. Press ") +
			keyStyle.Render("s") +
			mutedStyle.Render(" to manage settings, ") +
			keyStyle.Render("r") +
			mutedStyle.Render(" to check again.")
		lines = append(lines, "", tip)
	}

	lines = fitLines(lines, innerWidth, innerHeight)
	if indent != "" {
		for i, line := range lines {
			lines[i] = indent + line
		}
	}
	return pane(width, height, a.focus == paneList).Render(strings.Join(lines, "\n"))
}

func renderAgentBadge(installed, selected bool, cfg model.AgentSettings) string {
	if !cfg.Enabled {
		if selected {
			return accentStyle.Bold(true).Render("[× Disabled]")
		}
		return mutedStyle.Render("× Disabled")
	}
	if installed {
		return lipgloss.NewStyle().Foreground(c(colorPalette.Low)).Bold(true).Render("✓ Installed")
	}
	if selected {
		return badgeStyle.Render("↗ Install")
	}
	return accentStyle.Bold(true).Render("[↗ Install]")
}

func renderAgentCard(kind agent.Kind, installed bool, path string, selected bool, width int, cfg model.AgentSettings) string {
	cardInner := max(width-4, 16)
	badge := renderAgentBadge(installed, selected, cfg)

	prefix := "  "
	nameStyle := brightStyle
	if selected {
		prefix = accentStyle.Bold(true).Render("● ")
		nameStyle = accentStyle.Bold(true)
	}
	cmd := mutedStyle.Render("  " + kind.Binary)
	leftBudget := max(cardInner-lipgloss.Width(badge)-2, 8)
	name := nameStyle.Render(truncate(kind.Name, max(leftBudget-lipgloss.Width(prefix)-lipgloss.Width(cmd), 4)))
	left := prefix + name + cmd
	if lipgloss.Width(left) > leftBudget {
		left = prefix + nameStyle.Render(truncate(kind.Name, max(leftBudget-lipgloss.Width(prefix), 4)))
	}
	top := padRight(left, max(cardInner-lipgloss.Width(badge), 0)) + badge

	descStyle := mutedStyle
	if selected {
		descStyle = textStyle
	}
	wrapped := lipgloss.NewStyle().Width(max(cardInner-2, 8)).Render(kind.Description)
	descLines := strings.Split(wrapped, "\n")
	for i, line := range descLines {
		descLines[i] = "  " + descStyle.Render(line)
	}

	metaText := ""
	if installed {
		if path != "" {
			metaText = shortenHome(path)
		} else {
			metaText = "Found on PATH"
		}
	} else {
		metaText = "Not found on PATH · " + strings.TrimPrefix(kind.InstallURL, "https://")
	}
	meta := faintStyle.Render("  " + truncate(metaText, max(cardInner-2, 8)))

	bodyLines := append([]string{top}, descLines...)
	bodyLines = append(bodyLines, meta)
	if chips := agentConfigChips(cfg, cardInner); chips != "" {
		bodyLines = append(bodyLines, chips)
	}
	body := strings.Join(bodyLines, "\n")
	box := paneStyle.Width(width)
	if selected {
		box = focusedPaneStyle.Width(width)
	}
	return box.Render(body)
}

func renderCompactAgentRow(kind agent.Kind, installed, selected bool, width int, cfg model.AgentSettings) string {
	badge := renderAgentBadge(installed, selected, cfg)
	prefix := "  "
	nameStyle := textStyle
	if selected {
		prefix = accentStyle.Bold(true).Render("● ")
		nameStyle = accentStyle.Bold(true)
	}
	leftBudget := max(width-lipgloss.Width(badge)-2, 8)
	left := prefix + nameStyle.Render(truncate(kind.Name, max(leftBudget-2, 4)))
	row := padRight(left, max(width-lipgloss.Width(badge), 0)) + badge
	if selected {
		return paint(padRight(row, width), colorPalette.Selected)
	}
	return row
}

// agentConfigChips summarises an agent's custom settings on its card.
func cfgOrDefault(cfgs map[string]model.AgentSettings, kind agent.Kind) model.AgentSettings {
	if cfg, ok := cfgs[kind.ID]; ok {
		return cfg
	}
	return model.DefaultAgentSettings(kind.ID)
}

// agentConfigChips summarises an agent's custom settings on its card.
func agentConfigChips(cfg model.AgentSettings, width int) string {
	if cfg.IsDefault() {
		return ""
	}
	var chips []string
	if cfg.Model != "" {
		chips = append(chips, "model "+cfg.Model)
	}
	if cfg.Effort != "" {
		chips = append(chips, "effort "+cfg.Effort)
	}
	if cfg.BinaryPath != "" {
		chips = append(chips, "custom binary")
	}
	if cfg.ExtraArgs != "" {
		chips = append(chips, "+flags")
	}
	if cfg.Instructions != "" {
		chips = append(chips, "instructions")
	}
	if len(chips) == 0 {
		return ""
	}
	line := "  " + strings.Join(chips, " · ")
	return accentStyle.Render(truncate(line, max(width-2, 8)))
}

func (a App) agentsHelp() string {
	kind, ok := a.selectedAgent()
	if ok && !agentUsable(kind) {
		return hint(
			[2]string{"↑/↓", "choose"},
			[2]string{"enter", "install"},
			[2]string{"s", "settings"},
			[2]string{"r", "refresh"},
			[2]string{"tab", "sidebar"},
			[2]string{"?", "help"},
			[2]string{"q", "quit"},
		)
	}
	return hint(
		[2]string{"↑/↓", "choose"},
		[2]string{"o", "open webpage"},
		[2]string{"s", "settings"},
		[2]string{"r", "refresh"},
		[2]string{"tab", "sidebar"},
		[2]string{"?", "help"},
		[2]string{"q", "quit"},
	)
}
