package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// runningPaneMaxTasks caps the running pane so the task list keeps most of
// the middle column; the heading counts any tasks left out.
const runningPaneMaxTasks = 3

// runningPaneHeight is how tall the running pane above the task list is,
// or 0 when nothing runs or the terminal is too short to spare the room.
func (a App) runningPaneHeight(paneHeight int) int {
	shown := a.runningPaneTasks(paneHeight)
	if shown == 0 {
		return 0
	}
	return 3 + 2*shown
}

// runningPaneTasks is how many running tasks fit in the pane: each takes two
// lines, and the pane takes at most about two fifths of the column.
func (a App) runningPaneTasks(paneHeight int) int {
	if len(a.active) == 0 {
		return 0
	}
	fit := (paneHeight*2/5 - 3) / 2
	return clamp(min(len(a.active), runningPaneMaxTasks), 0, max(fit, 0))
}

// middleView stacks the running pane over the task list.
func (a App) middleView(width, height int) string {
	runningHeight := a.runningPaneHeight(height)
	if runningHeight == 0 {
		return a.listView(width, height)
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		a.runningView(width, runningHeight),
		a.listView(width, height-runningHeight))
}

// runningView lists the tasks being worked on in any project, so it's clear
// at a glance what is running.
func (a App) runningView(width, height int) string {
	now := time.Now()
	innerWidth := width - 4
	shown := clamp((height-3)/2, 0, len(a.active))

	heading := headingStyle.Render(truncate(fmt.Sprintf("RUNNING · %d", len(a.active)), innerWidth))
	if hidden := len(a.active) - shown; hidden > 0 {
		more := mutedStyle.Render(fmt.Sprintf("+%d more", hidden))
		heading = padRight(heading, max(innerWidth-lipgloss.Width(more), 0)) + more
	}
	lines := []string{heading}
	for _, task := range a.active[:shown] {
		lines = append(lines, a.runningTaskLines(task, innerWidth, now)...)
	}
	return pane(width, height, false).Render(strings.Join(lines, "\n"))
}

// runningTaskLines renders one running task in two lines: a marker, the
// title and its timer, then a short description, the agent and subtask
// progress.
func (a App) runningTaskLines(task model.Task, width int, now time.Time) []string {
	marker := lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Render("●")
	var clock string
	if running := task.Running(); running != nil {
		marker = timerStyle().Render("▶")
		clock = timerStyle().Render(formatClock(task.TrackedTime(now)))
	} else {
		clock = mutedStyle.Render(formatDuration(task.TrackedTime(now)))
	}
	if run := task.AgentRun; run != nil && run.Status.Active() && task.Running() == nil {
		marker = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("⟳")
	}
	title := strings.Join(strings.Fields(task.Title), " ")
	titleWidth := max(width-2-lipgloss.Width(clock)-1, 4)
	first := marker + " " + brightStyle.Render(truncate(title, titleWidth))
	first = padRight(first, max(width-lipgloss.Width(clock), 0)) + clock

	var meta []string
	if name := runningAgentName(task); name != "" {
		meta = append(meta, lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Render(name))
	}
	if total := len(task.Subtasks); total > 0 {
		done := 0
		for _, sub := range task.Subtasks {
			if sub.Done {
				done++
			}
		}
		meta = append(meta, progressStyle.Render(fmt.Sprintf("✓ %d/%d", done, total))+
			mutedStyle.Render(fmt.Sprintf(" %d left", total-done)))
	}
	if a.tagFilter != "" || task.ProjectName != a.activeProjectName() {
		meta = append(meta, mutedStyle.Render(task.ProjectName))
	}
	metaText := strings.Join(meta, mutedStyle.Render(" · "))
	descWidth := width - 2 - lipgloss.Width(metaText)
	if metaText != "" {
		descWidth -= 2
	}
	desc := ""
	if summary := shortDescription(task.Notes); summary != "" && descWidth >= 6 {
		desc = mutedStyle.Render(truncate(summary, descWidth))
	} else if summary == "" && descWidth >= 14 {
		desc = faintStyle.Render("No description")
	}
	second := "  " + desc
	if metaText != "" {
		second = padRight(second, max(width-lipgloss.Width(metaText), 0)) + metaText
	}
	return []string{padRight(first, width), lipgloss.NewStyle().MaxWidth(width).Render(padRight(second, width))}
}

// runningAgentName is the agent working on the task, or queued for it.
func runningAgentName(task model.Task) string {
	if run := task.AgentRun; run != nil && run.Status.Active() {
		return agent.Name(run.Agent)
	}
	if task.PendingAgent != "" {
		return agent.Name(task.PendingAgent) + " (queued)"
	}
	return ""
}

// shortDescription is the first non-empty line of a task's notes, with
// markdown list and heading markers dropped.
func shortDescription(notes string) string {
	for _, line := range strings.Split(notes, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#-*> "))
		if line != "" {
			return strings.Join(strings.Fields(line), " ")
		}
	}
	return ""
}
