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

// Hooks into the agent package, replaced in tests so no real agent runs.
var (
	startAgentRun  = agent.Start
	resumeAgentRun = agent.Resume
	stopAgentRun   = agent.Stop
	reapAgentRuns  = agent.ReapStale
	agentInstalled = func(k agent.Kind) bool { return k.Installed() }
)

// agentConfig returns an agent's stored settings, or the defaults when none
// are saved (enabled, auto-detected binary, CLI default options).
func agentConfig(kind agent.Kind) model.AgentSettings {
	cfg := model.DefaultAgentSettings(kind.ID)
	if currentStore == nil {
		return cfg
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stored, err := currentStore.AgentSettings(ctx, kind.ID)
	if err != nil {
		return cfg
	}
	return stored
}

// agentConfigs loads every stored agent setting once, for a render pass.
func agentConfigs() map[string]model.AgentSettings {
	out := make(map[string]model.AgentSettings, len(agent.Kinds))
	if currentStore == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	all, err := currentStore.AllAgentSettings(ctx)
	if err != nil {
		return out
	}
	return all
}

// usableWith reports whether the agent is enabled and its executable can be
// found, taking a custom binary path into account.
func usableWith(kind agent.Kind, cfgs map[string]model.AgentSettings) bool {
	cfg, ok := cfgs[kind.ID]
	if !ok {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	if !cfg.Enabled {
		return false
	}
	if cfg.BinaryPath != "" {
		return kind.ResolvePath(cfg.BinaryPath) != ""
	}
	return agentInstalled(kind)
}

// binaryWith is the executable path to show for an agent.
func binaryWith(kind agent.Kind, cfgs map[string]model.AgentSettings) string {
	if cfg, ok := cfgs[kind.ID]; ok && cfg.BinaryPath != "" {
		return kind.ResolvePath(cfg.BinaryPath)
	}
	if agentInstalled(kind) {
		return agentPath(kind)
	}
	return ""
}

// agentUsable reports whether the agent is enabled and its executable can be
// found, honouring a custom binary path.
func agentUsable(kind agent.Kind) bool {
	cfg := agentConfig(kind)
	if !cfg.Enabled {
		return false
	}
	if cfg.BinaryPath != "" {
		return kind.ResolvePath(cfg.BinaryPath) != ""
	}
	return agentInstalled(kind)
}

// agentDialog picks an agent for a task, or stops the one working on it.
type agentDialog struct {
	open    bool
	task    model.Task
	options []agentOption
	cursor  int
	// skills are the agent skills to save on the task when an agent is
	// chosen; skillPick edits them, opened with s.
	skills    []string
	skillPick skillPicker
	// answer, when set, shows the question the task's agent is waiting
	// on instead of the options; ctrl+x switches to the options.
	answer *answerForm
}

type agentOption struct {
	label    string
	meta     string
	kindID   string // empty for the stop and unassign options
	disabled bool
	unassign bool // drops the agent queued on the task
	resume   bool // continues the stopped or interrupted run
}

// agentStartedMsg reports an agent handed a task. queued is set when the
// task isn't started yet, so the agent waits for it.
type agentStartedMsg struct {
	name    string
	title   string
	queued  bool
	resumed bool
	session model.AgentSession
}

type agentUnassignedMsg struct{ name string }

type agentStoppedMsg struct{ name string }

func (a App) openAgentDialog() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	run := task.AgentRun
	d := agentDialog{open: true, task: *task, skills: append([]string(nil), task.Skills...)}
	if task.Question != nil {
		d.answer = newAnswerForm(*task.Question)
	}
	switch {
	case run != nil && run.Status.Active():
		d.options = []agentOption{{label: "Stop " + agent.Name(run.Agent), meta: "running"}}
	case d.answer != nil:
		// Asked outside a tickbox run: only the answer applies.
	case task.Status == model.StatusDone:
		a.errorText = "Task is done; reopen it to assign an agent"
		return a, nil
	case a.projectSource(task.ProjectID) == "":
		a.errorText = "Set the project's source location first: select it in the sidebar and press e"
		return a, nil
	default:
		if run != nil && run.CanResume() {
			option := agentOption{label: "Resume " + agent.Name(run.Agent), meta: "where it left off", resume: true}
			if kind, ok := agent.Lookup(run.Agent); ok && !agentUsable(kind) {
				option.meta, option.disabled = "not installed", true
			}
			d.options = append(d.options, option)
		}
		for _, kind := range agent.Kinds {
			option := agentOption{label: kind.Name, kindID: kind.ID}
			if !agentUsable(kind) {
				option.meta, option.disabled = "not installed", true
			}
			if kind.ID == task.PendingAgent {
				option.meta = "queued"
			} else if !option.disabled && run != nil && run.CanResume() {
				option.meta = "start over"
			}
			d.options = append(d.options, option)
		}
		if task.PendingAgent != "" {
			d.options = append(d.options, agentOption{label: "Unassign " + agent.Name(task.PendingAgent), unassign: true})
		}
		// Start on the first agent that can run.
		for i, option := range d.options {
			if !option.disabled {
				d.cursor = i
				break
			}
		}
	}
	a.errorText = ""
	a.agentDialog = d
	return a, nil
}

func (a App) projectSource(projectID int64) string {
	for _, project := range a.projects {
		if project.ID == projectID {
			return project.SourcePath
		}
	}
	return ""
}

// projectAccess returns the access level agents get on a project's tasks.
func (a App) projectAccess(projectID int64) model.AgentAccess {
	for _, project := range a.projects {
		if project.ID == projectID {
			return model.ParseAgentAccess(string(project.AgentAccess))
		}
	}
	return model.AccessFull
}

// projectSession returns the session mode agents use on a project's tasks.
func (a App) projectSession(projectID int64) model.AgentSession {
	for _, project := range a.projects {
		if project.ID == projectID {
			return model.ParseAgentSession(string(project.AgentSession))
		}
	}
	return model.SessionSeparate
}

func sessionLabel(session model.AgentSession) string {
	if model.ParseAgentSession(string(session)) == model.SessionSame {
		return "same session"
	}
	return "separate session"
}

// sessionFieldLabel names the task form's agent field with the session mode
// its agent will use, shortened to fit a narrow terminal.
func sessionFieldLabel(session model.AgentSession, width int) string {
	long, short := "Agent · separate session", "Agent · separate"
	if model.ParseAgentSession(string(session)) == model.SessionSame {
		long, short = "Agent · same session", "Agent · same"
	}
	switch {
	case width >= lipgloss.Width(long)+3:
		return long
	case width >= lipgloss.Width(short)+3:
		return short
	}
	return "Agent"
}

func (a App) updateAgentDialog(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d := &a.agentDialog
	if d.answer != nil {
		return a.updateAnswerForm(msg)
	}
	if len(d.options) == 0 {
		if msg.String() == "esc" || msg.String() == "A" {
			a.agentDialog = agentDialog{}
		}
		return a, nil
	}
	if d.skillPick.open {
		closed, cmd := d.skillPick.update(msg)
		if closed {
			d.skills = d.skillPick.selected
		}
		return a, cmd
	}
	switch msg.String() {
	case "s":
		if run := d.task.AgentRun; run != nil && run.Status.Active() {
			return a, nil
		}
		d.skillPick = newSkillPicker(a.projectSource(d.task.ProjectID), d.skills)
		return a, textinput.Blink
	case "esc", "A":
		a.agentDialog = agentDialog{}
		return a, nil
	case "up", "k", "shift+tab":
		d.cursor = clamp(d.cursor-1, 0, len(d.options)-1)
		return a, nil
	case "down", "j", "tab":
		d.cursor = clamp(d.cursor+1, 0, len(d.options)-1)
		return a, nil
	case "enter":
		option := d.options[d.cursor]
		if option.disabled {
			a.errorText = option.label + " isn't installed"
			return a, nil
		}
		task := d.task
		skills := d.skills
		a.agentDialog = agentDialog{}
		if (option.kindID != "" || option.resume) && skillsText(model.NormalizeSkills(skills)) != skillsText(task.Skills) {
			// Save the picked skills first so the agent's prompt has them.
			if err := saveTaskSkills(task.ID, skills); err != nil {
				a.errorText = err.Error()
				return a, nil
			}
			task.Skills = model.NormalizeSkills(skills)
		}
		if option.unassign {
			return a, unassignAgentCmd(task)
		}
		if option.resume {
			return a, resumeAgentCmd(a.dbPath, task, *task.AgentRun)
		}
		if option.kindID == "" {
			return a, stopAgentCmd(*task.AgentRun)
		}
		return a, startAgentCmd(a.dbPath, task, option.kindID, a.projectSession(task.ProjectID))
	}
	return a, nil
}

// saveTaskSkills stores the skills picked for a task.
func saveTaskSkills(taskID int64, skills []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return currentStore.SetTaskSkills(ctx, taskID, skills)
}

func startAgentCmd(dbPath string, task model.Task, kindID string, session model.AgentSession) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		started, err := agent.Assign(ctx, currentStore, dbPath, task.ID, kindID, startAgentRun)
		if err != nil {
			return errorMsg{err}
		}
		return agentStartedMsg{name: agent.Name(kindID), title: task.Title, queued: !started, session: session}
	}
}

func resumeAgentCmd(dbPath string, task model.Task, prev model.AgentRun) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := resumeAgentRun(ctx, currentStore, dbPath, prev); err != nil {
			return errorMsg{err}
		}
		return agentStartedMsg{name: agent.Name(prev.Agent), title: task.Title, resumed: true}
	}
}

func unassignAgentCmd(task model.Task) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.SetPendingAgent(ctx, task.ID, ""); err != nil {
			return errorMsg{err}
		}
		return agentUnassignedMsg{name: agent.Name(task.PendingAgent)}
	}
}

func stopAgentCmd(run model.AgentRun) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := stopAgentRun(ctx, currentStore, run); err != nil {
			return errorMsg{err}
		}
		return agentStoppedMsg{name: agent.Name(run.Agent)}
	}
}

func (a App) agentDialogView() string {
	d := a.agentDialog
	if d.answer != nil {
		return a.answerFormView()
	}
	if d.skillPick.open {
		return d.skillPick.view(a, "Skills for the agent", d.task.Title)
	}
	width := a.pickerWidth()
	inner := width - 8
	heading := brightStyle.Render("Assign an agent")
	if run := d.task.AgentRun; run != nil && run.Status.Active() {
		heading = brightStyle.Render("Agent at work")
	}
	cancel := mutedStyle.Render("esc to cancel")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel
	subject := mutedStyle.Render(truncate("“"+titleLine(d.task.Title, inner)+"”", inner))

	rows := make([]string, 0, len(d.options))
	for i, option := range d.options {
		selected := i == d.cursor
		prefix, nameStyle := "  ", textStyle
		if selected {
			prefix, nameStyle = cursorStyle.Render("› "), brightStyle
		}
		if option.disabled {
			nameStyle = mutedStyle
		}
		meta := mutedStyle.Render(option.meta)
		row := prefix + nameStyle.Render(truncate(option.label, inner-16))
		row = padRight(row, inner-lipgloss.Width(meta)-1) + meta + " "
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		rows = append(rows, row)
	}
	where := faintStyle.Render(truncate("Works in "+a.projectSource(d.task.ProjectID), inner))
	access := faintStyle.Render(truncate("Guarded: risky actions are blocked", inner))
	if a.projectAccess(d.task.ProjectID) == model.AccessFull {
		access = warningStyle().Render(truncate("⚠ Full access: no prompts or sandbox", inner))
	}
	session := infoStyle().Render(truncate("ⓘ Separate session (default): clean context", inner))
	if a.projectSession(d.task.ProjectID) == model.SessionSame {
		session = faintStyle.Render(truncate("Same session: shares context across tasks", inner))
	}
	lines := []string{header, subject, "", strings.Join(rows, "\n"), ""}
	if run := d.task.AgentRun; run == nil || !run.Status.Active() {
		skills := mutedStyle.Render("None")
		if len(d.skills) > 0 {
			skills = accentStyle.Render(truncate(skillsText(d.skills), max(inner-22, 6)))
		}
		lines = append(lines, inputLabelStyle.Render("SKILLS ")+skills+"  "+keyStyle.Render("s")+mutedStyle.Render(" pick"), "")
	}
	lines = append(lines, where, access, session)
	body := lipgloss.JoinVertical(lipgloss.Left, lines...)
	content := lipgloss.NewStyle().Padding(1, 3).Width(width - 2).Render(a.fixedWidth(body, inner))
	return paint(formModalStyle.Render(content), colorPalette.Surface)
}

// agentBadge is the marker shown before a task's title in the list while an
// agent works on it, or when its work needs a look.
func agentBadge(task model.Task) string {
	if task.Question != nil {
		return lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("?")
	}
	run := task.AgentRun
	if task.PendingAgent != "" && task.Status != model.StatusDone && (run == nil || !run.Status.Active()) {
		return lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Render("◇")
	}
	if run == nil {
		return ""
	}
	switch {
	case run.Status.Active():
		return lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("⟳")
	case task.Status == model.StatusDone:
		return ""
	case run.Status == model.AgentNeedsReview:
		return lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("◆")
	case run.Status == model.AgentFailed:
		return lipgloss.NewStyle().Foreground(c(colorPalette.Danger)).Bold(true).Render("✗")
	}
	return ""
}

// agentSection describes the task's latest agent run in the detail pane.
func agentSection(task model.Task, width int) string {
	run := task.AgentRun
	if task.PendingAgent != "" && task.Status != model.StatusDone && (run == nil || !run.Status.Active()) {
		return strings.Join([]string{
			sectionHeading("AGENT", agent.Name(task.PendingAgent), width),
			lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("◇ Queued"),
			mutedStyle.Render(wrapText("Starts when you start the task. Edit it first if you need to.", width)),
			"",
			keyStyle.Render("s") + mutedStyle.Render(" start task") + mutedStyle.Render(" · ") + keyStyle.Render("A") + mutedStyle.Render(" change"),
		}, "\n")
	}
	if run == nil {
		lines := []string{headingStyle.Render("AGENT")}
		if task.Question != nil {
			lines = append(lines, questionSection(*task.Question, width))
		} else if task.Status != model.StatusDone {
			lines = append(lines, mutedStyle.Render("Press ")+keyStyle.Render("A")+mutedStyle.Render(" to assign an agent"))
		} else {
			lines = append(lines, mutedStyle.Render("None"))
		}
		return strings.Join(lines, "\n")
	}
	lines := []string{sectionHeading("AGENT", agent.Name(run.Agent), width)}
	style := func(color string) lipgloss.Style { return lipgloss.NewStyle().Foreground(c(color)).Bold(true) }
	since := run.StartedAt.Local().Format("15:04")
	ended := ""
	if run.EndedAt != nil {
		ended = run.EndedAt.Local().Format("15:04")
	}
	switch run.Status {
	case model.AgentStarting:
		lines = append(lines, style(colorPalette.Info).Render("⟳ Starting")+mutedStyle.Render("  since "+since))
	case model.AgentRunning:
		working := "⟳ Working"
		if run.ResumedFrom > 0 {
			working = "⟳ Resumed"
		}
		lines = append(lines, style(colorPalette.Info).Render(working)+mutedStyle.Render("  since "+since))
	case model.AgentNeedsReview:
		lines = append(lines, style(colorPalette.Medium).Render("◆ Ready for review")+mutedStyle.Render("  finished "+ended))
	case model.AgentFailed:
		lines = append(lines, style(colorPalette.Danger).Render("✗ Failed")+mutedStyle.Render("  at "+ended))
	case model.AgentCancelled:
		lines = append(lines, mutedStyle.Render("■ Stopped at "+ended))
	}
	if task.Question != nil {
		lines = append(lines, "", questionSection(*task.Question, width))
	}
	if run.Error != "" && run.Status != model.AgentCancelled {
		lines = append(lines, errorStyle.Render(wrapText(run.Error, width)))
	}
	if summary := strings.TrimSpace(run.Summary); summary != "" {
		lines = append(lines, "", textStyle.Render(wrapText(summary, width)))
	}
	keys := []string{keyStyle.Render("L") + mutedStyle.Render(" log")}
	switch {
	case run.Status.Active():
		keys = append(keys, keyStyle.Render("A")+mutedStyle.Render(" stop"))
	case task.Status != model.StatusDone && run.CanResume():
		keys = append(keys, keyStyle.Render("A")+mutedStyle.Render(" resume or run again"))
	case task.Status != model.StatusDone:
		keys = append(keys, keyStyle.Render("A")+mutedStyle.Render(" run again"))
	}
	lines = append(lines, "", strings.Join(keys, mutedStyle.Render(" · ")))
	return strings.Join(lines, "\n")
}

// agentToast is the message shown when an agent starts.
func agentToast(msg agentStartedMsg) string {
	if msg.queued {
		return fmt.Sprintf("◇ %s will start on “%s” when you start it (s) · %s", msg.name, titleLine(msg.title, 28), sessionLabel(msg.session))
	}
	if msg.resumed {
		return fmt.Sprintf("▶ %s is resuming “%s” where it left off", msg.name, titleLine(msg.title, 32))
	}
	return fmt.Sprintf("▶ %s is working on “%s” (%s)", msg.name, titleLine(msg.title, 32), sessionLabel(msg.session))
}
