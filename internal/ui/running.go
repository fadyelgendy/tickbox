package ui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// runningPaneDefaultRows is how many running tasks the pane shows until it
// is resized with + and -; the heading counts any tasks left out.
const runningPaneDefaultRows = 5

// runningPaneMinListRows is how many lines the running pane always leaves
// for the task list below it, however large it is made.
const runningPaneMinListRows = 8

// runningPaneChrome is the pane's lines besides its task rows: two border
// lines, the heading and the column header.
const runningPaneChrome = 4

// runningPaneHeight is how tall the running pane above the task list is,
// or 0 when nothing runs or the terminal is too short to spare the room.
func (a App) runningPaneHeight(paneHeight int) int {
	shown := a.runningPaneTasks(paneHeight)
	if shown == 0 {
		return 0
	}
	return runningPaneChrome + shown
}

// runningPaneTasks is how many running tasks fit in the pane: each takes one
// line, up to the size picked with + and -, leaving room for the task list.
func (a App) runningPaneTasks(paneHeight int) int {
	if len(a.active) == 0 {
		return 0
	}
	fit := paneHeight - runningPaneMinListRows - runningPaneChrome
	return clamp(min(len(a.active), a.runningRowsLimit()), 0, max(fit, 0))
}

// runningRowsLimit is the most task rows the running pane shows.
func (a App) runningRowsLimit() int {
	if a.runningRows <= 0 {
		return runningPaneDefaultRows
	}
	return a.runningRows
}

// resizeRunningPane grows or shrinks the running pane by delta rows, within
// what the running tasks and the window allow.
func (a App) resizeRunningPane(delta int) App {
	most := max(len(a.active), 1)
	if _, _, _, h := a.paneGeometry(); h > 0 {
		most = min(most, max(h-runningPaneMinListRows-runningPaneChrome, 1))
	}
	a.runningRows = clamp(min(a.runningRowsLimit(), most)+delta, 1, most)
	return a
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

// runningRow is one running task's cells, before they are laid out.
type runningRow struct {
	marker, title, desc, agent, subtasks, project, clock string
}

// runningColumns are the widths of the running table's optional columns; 0
// leaves a column out.
type runningColumns struct {
	agent, subtasks, project, clock int
}

// runningView lists the tasks being worked on in any project as a table, so
// it's clear at a glance what is running: the task and a short description,
// the agent on it, subtask progress, its project and the time tracked.
func (a App) runningView(width, height int) string {
	now := time.Now()
	innerWidth := width - 4
	shown := clamp(height-runningPaneChrome, 0, len(a.active))

	heading := headingStyle.Render(truncate(fmt.Sprintf("RUNNING · %d", len(a.active)), innerWidth))
	if hidden := len(a.active) - shown; hidden > 0 {
		more := mutedStyle.Render(fmt.Sprintf("+%d more", hidden))
		heading = padRight(heading, max(innerWidth-lipgloss.Width(more), 0)) + more
	}

	rows := make([]runningRow, shown)
	for i, task := range a.active[:shown] {
		rows[i] = a.runningRow(task, now)
	}
	cols := runningTableColumns(rows, innerWidth)

	lines := []string{heading, runningHeaderLine(cols, innerWidth)}
	for _, row := range rows {
		lines = append(lines, runningRowLine(row, cols, innerWidth))
	}
	return pane(width, height, false).Render(strings.Join(lines, "\n"))
}

// runningRow collects the cells of one running task.
func (a App) runningRow(task model.Task, now time.Time) runningRow {
	row := runningRow{
		marker: lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Render("●"),
		title:  strings.Join(strings.Fields(task.Title), " "),
		desc:   shortDescription(task.Notes),
		agent:  runningAgentName(task),
		clock:  mutedStyle.Render(formatDuration(task.TrackedTime(now))),
	}
	if running := task.Running(); running != nil {
		row.marker = timerStyle().Render("▶")
		row.clock = timerStyle().Render(formatClock(task.TrackedTime(now)))
	} else if run := task.AgentRun; run != nil && run.Status.Active() {
		row.marker = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("⟳")
	}
	if total := len(task.Subtasks); total > 0 {
		done := 0
		for _, sub := range task.Subtasks {
			if sub.Done {
				done++
			}
		}
		row.subtasks = progressStyle.Render(fmt.Sprintf("✓ %d/%d", done, total)) +
			mutedStyle.Render(fmt.Sprintf(" %d left", total-done))
	}
	row.project = task.ProjectName
	return row
}

// runningTableColumns sizes each optional column to its widest cell, and
// leaves out empty columns, then the least important ones while the task
// column would get too narrow.
func runningTableColumns(rows []runningRow, width int) runningColumns {
	cols := runningColumns{clock: lipgloss.Width("TIME")}
	for _, row := range rows {
		cols.clock = max(cols.clock, lipgloss.Width(row.clock))
		if row.agent != "" {
			cols.agent = min(max(cols.agent, max(lipgloss.Width(row.agent), lipgloss.Width("AGENT"))), 22)
		}
		if row.subtasks != "" {
			cols.subtasks = max(cols.subtasks, max(lipgloss.Width(row.subtasks), lipgloss.Width("SUBTASKS")))
		}
		if row.project != "" {
			cols.project = min(max(cols.project, max(lipgloss.Width(row.project), lipgloss.Width("PROJECT"))), 16)
		}
	}
	const minTask = 18
	for _, drop := range []*int{&cols.project, &cols.agent, &cols.subtasks} {
		if runningTaskWidth(cols, width) >= minTask {
			break
		}
		*drop = 0
	}
	return cols
}

// runningTaskWidth is what's left for the task column: the row minus the
// marker and each shown column with its two-space gap.
func runningTaskWidth(cols runningColumns, width int) int {
	used := 2 + cols.clock + 2
	for _, w := range []int{cols.agent, cols.subtasks, cols.project} {
		if w > 0 {
			used += w + 2
		}
	}
	return max(width-used, 4)
}

// runningCells lays out a row's cells after the task column.
func runningCells(cols runningColumns, agent, subtasks, project, clock string) string {
	var out string
	if cols.agent > 0 {
		out += "  " + padRight(truncate(agent, cols.agent), cols.agent)
	}
	if cols.subtasks > 0 {
		out += "  " + padRight(subtasks, cols.subtasks)
	}
	if cols.project > 0 {
		out += "  " + padRight(truncate(project, cols.project), cols.project)
	}
	return out + "  " + padLeft(clock, cols.clock)
}

// runningHeaderLine names the running table's columns.
func runningHeaderLine(cols runningColumns, width int) string {
	taskWidth := runningTaskWidth(cols, width)
	line := "  " + padRight("TASK", taskWidth) + runningCells(cols, "AGENT", "SUBTASKS", "PROJECT", "TIME")
	return faintStyle.Render(truncate(line, width))
}

// runningRowLine renders one running task as a table row: the title in
// bright, followed by its short description where there is room.
func runningRowLine(row runningRow, cols runningColumns, width int) string {
	taskWidth := runningTaskWidth(cols, width)
	task := brightStyle.Render(truncate(row.title, taskWidth))
	if room := taskWidth - lipgloss.Width(row.title) - 2; row.desc != "" && room >= 8 {
		task += "  " + mutedStyle.Render(truncate(row.desc, room))
	}
	agent := row.agent
	if agent != "" {
		agent = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Render(truncate(agent, max(cols.agent, 1)))
	}
	project := row.project
	if project != "" {
		project = mutedStyle.Render(truncate(project, max(cols.project, 1)))
	}
	line := row.marker + " " + padRight(task, taskWidth) + runningCells(cols, agent, row.subtasks, project, row.clock)
	return lipgloss.NewStyle().MaxWidth(width).Render(padRight(line, width))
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

// isRunning reports whether the task is in the running pane: started,
// timed, or with an agent at work.
func (a App) isRunning(id int64) bool {
	for _, task := range a.active {
		if task.ID == id {
			return true
		}
	}
	return false
}

// runningRowColor is the background that marks running tasks in the task
// list: a faint wash of the accent, lighter than the selection.
func runningRowColor() string { return blend(colorPalette.Background, colorPalette.Accent, 0.1) }
