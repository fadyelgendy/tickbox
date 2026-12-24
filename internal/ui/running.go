package ui

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// isHome reports whether Home is showing: Home is picked in the sidebar
// and no tag filter (which spans every project) is set.
func (a App) isHome() bool { return a.project == sidebarHome && a.tagFilter == "" }

// middleView shows Home, Agents, or the task list of the project or tag picked.
func (a App) middleView(width, height int) string {
	if a.isHome() {
		return a.homeView(width, height)
	}
	if a.isAgents() {
		return a.agentsView(width, height)
	}
	return a.listView(width, height)
}

// statCard is one number on Home's stats cards.
type statCard struct {
	label string
	value int
	color string
}

func (a App) statCards() []statCard {
	overdue := colorPalette.Danger
	if a.stats.Overdue == 0 {
		overdue = colorPalette.Muted
	}
	return []statCard{
		{"OPEN", a.stats.Open, colorPalette.Bright},
		{"DUE TODAY", a.stats.DueToday, colorPalette.Medium},
		{"OVERDUE", a.stats.Overdue, overdue},
		{"UPCOMING", max(a.stats.Upcoming, 0), colorPalette.Info},
		{"RUNNING", len(a.active), colorPalette.Accent},
		{"DONE TODAY", a.stats.DoneToday, colorPalette.Low},
	}
}

// statCardMinWidth is the narrowest a stats card gets, borders included.
const statCardMinWidth = 14

// statCardsView lays the stats cards out in as few rows as fit the width:
// all six side by side, or three or two to a row.
func (a App) statCardsView(width int) []string {
	cards := a.statCards()
	perRow := 2
	for _, n := range []int{6, 3} {
		if n*statCardMinWidth+(n-1) <= width {
			perRow = n
			break
		}
	}
	// Cards share the width, the leftover columns going to the first ones.
	room := width - (perRow - 1)
	var out []string
	for start := 0; start < len(cards); start += perRow {
		row := make([]string, 0, perRow*2)
		for i, card := range cards[start:min(start+perRow, len(cards))] {
			if i > 0 {
				row = append(row, " ")
			}
			cardWidth := max(room/perRow, 8)
			if i < room%perRow {
				cardWidth++
			}
			inner := cardWidth - 4
			number := lipgloss.NewStyle().Foreground(c(card.color)).Bold(true).Render(truncate(fmt.Sprint(card.value), inner))
			label := mutedStyle.Render(truncate(card.label, inner))
			row = append(row, paneStyle.Width(cardWidth).Render(number+"\n"+label))
		}
		out = append(out, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, row...), "\n")...)
	}
	return out
}

// homeLayout holds Home's pre-table lines and the geometry of the visible
// running rows so rendering and mouse hit-testing stay in exact sync.
type homeLayout struct {
	innerWidth     int
	innerHeight    int
	indentLen      int
	lines          []string
	tableStart     int // inner line index of the first running row, or -1
	offset         int
	end            int
	kanbanBtnStart int // inner X start of the "Kanban board" button on line 0
	kanbanBtnEnd   int // inner X exclusive end of the "Kanban board" button
}

func homeKanbanButton() string {
	if noColor() {
		return "[ Kanban board ]"
	}
	return lipgloss.NewStyle().
		Background(c(colorPalette.Selected)).
		Foreground(c(colorPalette.Accent)).
		Bold(true).
		Padding(0, 1).
		Render("▤ Kanban board")
}

func (a App) homeRunningLayout(width, height int, now time.Time) homeLayout {
	paneWidth, innerHeight := width-4, height-2
	innerWidth := min(paneWidth, homeMaxWidth)
	indentLen := max((paneWidth-innerWidth)/2, 0)

	date := mutedStyle.Render(now.Format("Mon 2 Jan"))
	title := headingStyle.Render("HOME")
	kanbanBtn := homeKanbanButton()
	kanbanBtnWidth := lipgloss.Width(kanbanBtn)
	rightPart := kanbanBtn + "  " + date
	rightWidth := lipgloss.Width(rightPart)
	hintText := ""
	if a.focus != paneSidebar {
		if len(a.active) > 0 {
			hintText = mutedStyle.Render("  ·  ") + keyStyle.Render("click/enter") + mutedStyle.Render(" details  ·  ") + keyStyle.Render("K") + mutedStyle.Render(" kanban  ·  ") + keyStyle.Render("tab") + mutedStyle.Render(" sidebar")
		} else {
			hintText = mutedStyle.Render("  ·  ") + keyStyle.Render("K") + mutedStyle.Render(" kanban  ·  ") + keyStyle.Render("tab") + mutedStyle.Render(" sidebar")
		}
	}
	leftBudget := max(innerWidth-rightWidth-1, lipgloss.Width(title))
	leftPart := title
	if hintText != "" && lipgloss.Width(title+hintText) <= leftBudget {
		leftPart = title + hintText
	} else if a.focus != paneSidebar {
		shortHint := mutedStyle.Render("  ·  ") + keyStyle.Render("K") + mutedStyle.Render(" kanban  ·  ") + keyStyle.Render("tab") + mutedStyle.Render(" sidebar")
		if lipgloss.Width(title+shortHint) <= leftBudget {
			leftPart = title + shortHint
		}
	}
	gap := max(innerWidth-lipgloss.Width(leftPart)-rightWidth, 1)
	headerLine := leftPart + strings.Repeat(" ", gap) + rightPart
	kanbanBtnStart := lipgloss.Width(leftPart) + gap
	kanbanBtnEnd := kanbanBtnStart + kanbanBtnWidth

	lines := []string{headerLine, ""}
	lines = append(lines, a.statCardsView(innerWidth)...)
	lines = append(lines, "")

	// The charts show, a row at a time, while they leave the running table
	// room for its heading and a few rows.
	runningNeed := 4
	if len(a.active) > 0 {
		n := min(len(a.active), 3)
		runningNeed = 2 + 2*n - 1
	}
	shown := false
	for _, row := range a.chartsView(innerWidth) {
		if len(lines)+len(row)+1+runningNeed > innerHeight {
			break
		}
		lines = append(lines, row...)
		shown = true
	}
	if shown {
		lines = append(lines, "")
	}

	out := homeLayout{
		innerWidth:     innerWidth,
		innerHeight:    innerHeight,
		indentLen:      indentLen,
		lines:          lines,
		tableStart:     -1,
		kanbanBtnStart: kanbanBtnStart,
		kanbanBtnEnd:   kanbanBtnEnd,
	}
	if len(a.active) == 0 {
		return out
	}
	// The table gets what the cards and charts leave; it scrolls to keep
	// the selected task in view, leaving a subtle border line between rows.
	space := max(innerHeight-len(lines)-2, 1)
	visible := max((space+1)/2, 1)
	out.offset = clamp(a.selected-visible+1, 0, max(len(a.active)-visible, 0))
	out.end = min(out.offset+visible, len(a.active))
	// Two header lines sit above the first task row (RUNNING heading + column names).
	out.tableStart = len(lines) + 2
	return out
}

// homeRunningHitTest returns the index into a.active of the running task
// row at terminal cell (x, y), or (-1, false) if the point is elsewhere.
func (a App) homeRunningHitTest(x, y int) (int, bool) {
	if !a.isHome() || len(a.active) == 0 {
		return -1, false
	}
	sidebarWidth, listWidth, _, paneHeight := a.paneGeometry()
	layout := a.homeRunningLayout(listWidth, paneHeight, time.Now())
	if layout.tableStart < 0 {
		return -1, false
	}
	paneX := a.horizontalMargin()
	if sidebarWidth > 0 {
		paneX += sidebarWidth + 1
	}
	// paneStyle has 1-cell border + 1-cell horizontal padding.
	contentX := paneX + 2 + layout.indentLen
	// verticalMargin + 1 header line + 1 top border line.
	contentY := a.verticalMargin() + 2
	if x < contentX || x >= contentX+layout.innerWidth {
		return -1, false
	}
	innerY := y - contentY
	if innerY < layout.tableStart || innerY >= layout.innerHeight {
		return -1, false
	}
	rel := innerY - layout.tableStart
	// Rows are separated by 1-line borders, so even offsets are task rows.
	if rel%2 != 0 {
		return -1, false
	}
	idx := layout.offset + rel/2
	if idx < layout.offset || idx >= layout.end {
		return -1, false
	}
	return idx, true
}

// homeKanbanHitTest reports whether terminal cell (x, y) clicks Home's
// "Kanban board" button.
func (a App) homeKanbanHitTest(x, y int) bool {
	if !a.isHome() {
		return false
	}
	sidebarWidth, listWidth, _, paneHeight := a.paneGeometry()
	layout := a.homeRunningLayout(listWidth, paneHeight, time.Now())
	paneX := a.horizontalMargin()
	if sidebarWidth > 0 {
		paneX += sidebarWidth + 1
	}
	contentX := paneX + 2 + layout.indentLen
	contentY := a.verticalMargin() + 2
	return y == contentY && x >= contentX+layout.kanbanBtnStart && x < contentX+layout.kanbanBtnEnd
}

// homeView is the screen the app opens on: today's numbers as stats cards,
// charts of the last two weeks and the open tasks, and the table of tasks
// being worked on in any project. The running tasks are the list here, so
// they can be selected and acted on. Home takes the whole width; on wide
// terminals its content stays centered, at most homeMaxWidth wide.
func (a App) homeView(width, height int) string {
	now := time.Now()
	layout := a.homeRunningLayout(width, height, now)
	innerWidth, innerHeight := layout.innerWidth, layout.innerHeight
	indent := strings.Repeat(" ", layout.indentLen)
	lines := layout.lines

	heading := headingStyle.Render(fmt.Sprintf("RUNNING · %d", len(a.active)))
	if len(a.active) == 0 {
		lines = append(lines, heading, "",
			mutedStyle.Render("Nothing is running."),
			mutedStyle.Render("Start a task with ")+keyStyle.Render("s")+mutedStyle.Render(" or hand it to an agent with ")+keyStyle.Render("A")+mutedStyle.Render("."))
		return a.homePane(width, height, lines, innerWidth, innerHeight, indent)
	}

	offset, end := layout.offset, layout.end
	if hidden := len(a.active) - (end - offset); hidden > 0 {
		more := mutedStyle.Render(fmt.Sprintf("%d–%d of %d", offset+1, end, len(a.active)))
		heading = padRight(heading, max(innerWidth-lipgloss.Width(more), 0)) + more
	}
	rows := make([]runningRow, 0, end-offset)
	for _, task := range a.active[offset:end] {
		rows = append(rows, a.runningRow(task, now))
	}
	cols := runningTableColumns(rows, innerWidth)
	lines = append(lines, heading, runningHeaderLine(cols, innerWidth))
	rowSep := rowBorderStyle.Render(strings.Repeat("─", max(innerWidth, 1)))
	for i, row := range rows {
		if i > 0 {
			lines = append(lines, rowSep)
		}
		line := runningRowLine(row, cols, innerWidth)
		if offset+i == a.selected {
			line = paint(line, colorPalette.Selected)
		}
		lines = append(lines, line)
	}
	return a.homePane(width, height, lines, innerWidth, innerHeight, indent)
}

// homePane frames Home's lines in its pane, indented to center them.
func (a App) homePane(width, height int, lines []string, innerWidth, innerHeight int, indent string) string {
	lines = fitLines(lines, innerWidth, innerHeight)
	if indent != "" {
		for i, line := range lines {
			lines[i] = indent + line
		}
	}
	return pane(width, height, a.focus == paneList).Render(strings.Join(lines, "\n"))
}

// fitLines cuts or pads lines to exactly height lines of at most width.
func fitLines(lines []string, width, height int) []string {
	if len(lines) > height {
		lines = lines[:max(height, 0)]
	}
	for i, line := range lines {
		lines[i] = lipgloss.NewStyle().MaxWidth(width).Render(line)
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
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
	if task.Question != nil {
		row.marker = lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("?")
		row.desc = "Needs you (A): " + strings.Join(strings.Fields(task.Question.Question), " ")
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

// runningCells lays out a row's cells after the task column. The cells
// may be styled already, so they are cut to width keeping their styles.
func runningCells(cols runningColumns, agent, subtasks, project, clock string) string {
	var out string
	if cols.agent > 0 {
		out += "  " + padRight(ansi.Truncate(agent, cols.agent, "…"), cols.agent)
	}
	if cols.subtasks > 0 {
		out += "  " + padRight(subtasks, cols.subtasks)
	}
	if cols.project > 0 {
		out += "  " + padRight(ansi.Truncate(project, cols.project, "…"), cols.project)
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

var (
	noteMarkers  = regexp.MustCompile(`^([#>]+|[-*+])\s+`)
	noteEmphasis = strings.NewReplacer("**", "", "__", "", "`", "")
)

// shortDescription is the first non-empty line of a task's notes, with
// markdown markers dropped.
func shortDescription(notes string) string {
	for _, line := range strings.Split(notes, "\n") {
		line = strings.TrimSpace(noteMarkers.ReplaceAllString(strings.TrimSpace(line), ""))
		line = noteEmphasis.Replace(line)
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
