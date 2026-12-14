package ui

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func (a App) headerView() string {
	labels := []string{"All", "Today", "Upcoming", "Done"}
	counts := []int{a.stats.Total, a.stats.DueToday, a.stats.Upcoming, a.stats.Done}
	if counts[2] < 0 {
		counts[2] = 0
	}
	tabs := make([]string, len(labels))
	for i, label := range labels {
		text := fmt.Sprintf("%s %d", label, counts[i])
		if viewTab(i) == a.view {
			tabs[i] = tabActiveStyle.Render(text)
		} else {
			tabs[i] = tabStyle.Render(text)
		}
	}
	filterHint := mutedStyle.Render("/ filter…")
	if a.query != "" || a.tagFilter != "" {
		parts := make([]string, 0, 2)
		if a.query != "" {
			parts = append(parts, "/ "+a.query)
		}
		if a.tagFilter != "" {
			parts = append(parts, "#"+a.tagFilter)
		}
		filterHint = accentStyle.Render(strings.Join(parts, "  "))
	}
	width := a.contentWidth()
	tabGap := "   "
	if width < 90 {
		tabGap = "  "
	}
	header := badgeStyle.Render(AppName) + tabGap + strings.Join(tabs, tabGap)
	gap := max(width-lipgloss.Width(header)-lipgloss.Width(filterHint), 1)
	return lipgloss.NewStyle().MaxWidth(width).Render(padRight(header+strings.Repeat(" ", gap)+filterHint, width))
}

func (a App) paneView() string {
	sidebarWidth, listWidth, detailWidth, paneHeight := a.paneGeometry()
	panes := make([]string, 0, 5)
	if sidebarWidth > 0 {
		panes = append(panes, a.sidebarView(sidebarWidth, paneHeight), paneSpacer(paneHeight))
	}
	panes = append(panes, a.middleView(listWidth, paneHeight))
	if detailWidth > 0 {
		panes = append(panes, paneSpacer(paneHeight), a.detailView(detailWidth, paneHeight))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, panes...)
}

func paneSpacer(height int) string {
	if height <= 0 {
		return ""
	}
	return strings.Repeat(" \n", height-1) + " "
}

func pane(width, height int, focused bool) lipgloss.Style {
	if focused {
		return focusedPaneStyle.Width(width).Height(height)
	}
	return paneStyle.Width(width).Height(height)
}

func (a App) sidebarView(width, height int) string {
	innerWidth, innerHeight := width-4, height-2
	// Home and Agents sit above the projects; the app opens on Home.
	home := "⌂ Home"
	homeStyle, countStyle := textStyle, mutedStyle
	if a.project == sidebarHome {
		homeStyle, countStyle = accentStyle.Bold(true), accentStyle.Bold(true)
		if a.tagFilter != "" {
			homeStyle, countStyle = mutedStyle, mutedStyle
		}
	}
	homeCount := ""
	if len(a.active) > 0 {
		homeCount = fmt.Sprintf("▶ %d", len(a.active))
	}
	homeRow := homeStyle.Render(home) + strings.Repeat(" ", max(innerWidth-lipgloss.Width(home)-lipgloss.Width(homeCount), 1)) + countStyle.Render(homeCount)
	if a.project == sidebarHome && a.focus == paneSidebar && a.sidebarTag < 0 {
		homeRow = paint(homeRow, colorPalette.Selected)
	}
	agentsLabel := "◈ Agents"
	agentsStyle, agentsCountStyle := textStyle, mutedStyle
	if a.project == sidebarAgents {
		agentsStyle, agentsCountStyle = accentStyle.Bold(true), accentStyle.Bold(true)
		if a.tagFilter != "" || a.query != "" {
			agentsStyle, agentsCountStyle = mutedStyle, mutedStyle
		}
	}
	agentsCount := fmt.Sprintf("%d/%d", installedAgentsCount(), len(agent.Kinds))
	agentsRow := agentsStyle.Render(agentsLabel) + strings.Repeat(" ", max(innerWidth-lipgloss.Width(agentsLabel)-lipgloss.Width(agentsCount), 1)) + agentsCountStyle.Render(agentsCount)
	if a.project == sidebarAgents && a.focus == paneSidebar && a.sidebarTag < 0 {
		agentsRow = paint(agentsRow, colorPalette.Selected)
	}
	sep := faintStyle.Render(strings.Repeat("─", max(innerWidth, 1)))
	lines := []string{homeRow, agentsRow, sep, headingStyle.Render("PROJECTS")}
	if len(a.projects) == 0 && a.projectEdit != projectEditNew {
		lines = append(lines, mutedStyle.Render("none · n to add"))
	}
	inputRow := func() string {
		input := a.projectInput
		input.SetWidth(max(innerWidth-3, 4))
		return paint(padRight(cursorStyle.Render("› ")+input.View(), innerWidth), colorPalette.Selected)
	}
	for i, project := range a.projects {
		if a.projectEdit == projectEditRename && project.ID == a.projectEditID {
			lines = append(lines, inputRow())
			continue
		}
		selected := i == a.project
		name := project.Name
		nameStyle, countStyle := textStyle, mutedStyle
		switch {
		case selected && a.tagFilter != "":
			// A tag filter spans every project, so the project marker is
			// shown dimmed and hollow rather than as the active project.
			name = "○ " + name
			nameStyle, countStyle = mutedStyle, mutedStyle
		case selected:
			name = "● " + name
			nameStyle = accentStyle.Bold(true)
			countStyle = accentStyle.Bold(true)
		}
		count := fmt.Sprintf("%d", project.OpenCount)
		name = truncate(name, max(innerWidth-len(count)-1, 4))
		gap := max(innerWidth-lipgloss.Width(name)-lipgloss.Width(count), 1)
		row := nameStyle.Render(name) + strings.Repeat(" ", gap) + countStyle.Render(count)
		if selected && a.focus == paneSidebar && a.sidebarTag < 0 {
			row = paint(row, colorPalette.Selected)
		}
		lines = append(lines, row)
	}
	if a.projectEdit == projectEditNew {
		lines = append(lines, inputRow())
	}
	if !a.showTags {
		heading := headingStyle.Render(fmt.Sprintf("TAGS (%d)", len(a.tags)))
		lines = append(lines, sep, padRight(heading, innerWidth-1)+mutedStyle.Render("T"))
		if a.tagFilter != "" {
			lines = append(lines, padRight(accentStyle.Render("#"+truncate(a.tagFilter, max(innerWidth-8, 4))), innerWidth-6)+accentStyle.Render("filter"))
		}
	} else {
		lines = append(lines, sep, headingStyle.Render("TAGS"))
		if len(a.tags) == 0 {
			lines = append(lines, mutedStyle.Render("none"))
		}
	}
	for i, tag := range a.tags {
		if !a.showTags {
			break
		}
		if a.projectEdit == projectEditTag && tag.ID == a.projectEditID {
			lines = append(lines, inputRow())
			continue
		}
		active := strings.EqualFold(strings.TrimPrefix(a.tagFilter, "#"), tag.Name)
		marker := ""
		if active {
			marker = accentStyle.Render("filter")
		}
		name := "#" + truncate(tag.Name, max(innerWidth-lipgloss.Width(marker)-2, 4))
		style := tagColor(tag.Color)
		if active {
			style = style.Bold(true)
		}
		row := padRight(style.Render(name), innerWidth-lipgloss.Width(marker)) + marker
		if a.focus == paneSidebar && i == a.sidebarTag {
			row = paint(row, colorPalette.Selected)
		}
		lines = append(lines, row)
	}
	if len(lines) > innerHeight {
		lines = lines[:innerHeight]
	}
	for len(lines) < innerHeight {
		lines = append(lines, "")
	}
	return pane(width, height, a.focus == paneSidebar).Render(strings.Join(lines, "\n"))
}

func (a App) rows() []taskRow {
	now := time.Now()
	out := make([]taskRow, 0, len(a.tasks))
	seenSections := make(map[string]struct{})
	for _, task := range a.tasks {
		section := ""
		if a.view == tabAll || a.view == tabToday {
			switch {
			case task.Status == model.StatusDone:
				section = "DONE"
			case isOverdue(task.DueAt, task.Status, now):
				section = "OVERDUE"
			case task.DueAt != nil && sameDay(*task.DueAt, now):
				section = "TODAY"
			case task.DueAt != nil:
				section = "UPCOMING"
			default:
				section = "NO DUE"
			}
		}
		if a.view == tabUpcoming {
			section = "UPCOMING"
		}
		if a.view == tabDone {
			section = "DONE"
		}
		if _, seen := seenSections[section]; !seen {
			seenSections[section] = struct{}{}
			out = append(out, taskRow{section: section})
		}
		out = append(out, taskRow{task: task})
	}
	return out
}

func sameDay(a, b time.Time) bool {
	al, bl := a.Local(), b.Local()
	return al.Year() == bl.Year() && al.YearDay() == bl.YearDay()
}

func (a App) listView(width, height int) string {
	now := time.Now()
	innerWidth, innerHeight := width-4, height-2
	project := a.activeProjectName()
	heading := fmt.Sprintf("%s · %d TASKS", strings.ToUpper(project), len(a.tasks))
	if a.tagFilter != "" {
		heading = fmt.Sprintf("#%s · %d TASKS · ALL PROJECTS", strings.ToUpper(a.tagFilter), len(a.tasks))
	}
	sortLabels := map[store.Sort]string{
		store.SortDue: "due ↑", store.SortPriority: "priority ↓", store.SortCreated: "created ↓", store.SortTitle: "title ↑",
	}

	// Build the scrollable body, remembering which lines belong to the
	// selected task so it can be kept in view.
	body := make([]string, 0, len(a.tasks)*2)
	selStart, selEnd := 0, 0
	firstSection := true
	inSection := false
	rowSep := rowBorderStyle.Render(strings.Repeat("─", max(innerWidth, 1)))
	for _, row := range a.rows() {
		if row.task.ID == 0 {
			style := sectionStyle
			if row.section == "OVERDUE" {
				style = sectionDangerStyle
			}
			if !firstSection {
				body = append(body, "")
			}
			body = append(body, style.Render(row.section))
			firstSection = false
			inSection = false
			continue
		}
		if inSection {
			body = append(body, rowSep)
		}
		selected := rowIndexByID(a.tasks, row.task.ID) == a.selected
		lines := a.taskRowView(row.task, innerWidth, now, selected)
		if selected {
			selStart, selEnd = len(body), len(body)+len(lines)-1
		}
		body = append(body, lines...)
		inSection = true
	}
	if len(a.tasks) == 0 {
		body = append(body,
			mutedStyle.Render("No tasks yet."),
			mutedStyle.Render("Press ")+keyStyle.Render("a")+mutedStyle.Render(" to add one."),
		)
	}

	sortText := mutedStyle.Render("sort: " + sortLabels[a.sort])
	headingText := headingStyle.Render(truncate(heading, max(innerWidth-lipgloss.Width(sortText)-1, 4)))
	headingGap := max(innerWidth-lipgloss.Width(headingText)-lipgloss.Width(sortText), 1)
	lines := []string{headingText + strings.Repeat(" ", headingGap) + sortText, ""}
	if a.filtering {
		prompt := a.filter.View()
		if a.filterTag {
			prompt = accentStyle.Render("#") + prompt
		}
		lines = append(lines, inputFocusedBorderStyle.Width(innerWidth).Render(prompt))
	}

	positionText := fmt.Sprintf("%d/%d", min(a.selected+1, len(a.tasks)), len(a.tasks))
	position := mutedStyle.Render(positionText)
	trackWidth := max(innerWidth-lipgloss.Width(position)-1, 1)
	thumbWidth := trackWidth
	if len(body) > 0 {
		visible := max(innerHeight-len(lines)-1, 1)
		thumbWidth = clamp(trackWidth*min(visible, len(body))/len(body), 1, trackWidth)
	}
	thumbStart := 0
	if len(a.tasks) > 1 {
		thumbStart = (trackWidth - thumbWidth) * a.selected / (len(a.tasks) - 1)
	}
	track := faintStyle.Render(strings.Repeat("─", thumbStart)) +
		mutedStyle.Render(strings.Repeat("─", thumbWidth)) +
		faintStyle.Render(strings.Repeat("─", trackWidth-thumbStart-thumbWidth))
	footer := []string{position + " " + track}

	visibleRows := max(innerHeight-len(lines)-len(footer), 1)
	offset := clamp(selEnd-visibleRows+1, 0, max(len(body)-visibleRows, 0))
	offset = clamp(offset, 0, selStart)
	end := min(offset+visibleRows, len(body))
	lines = append(lines, body[offset:end]...)
	for len(lines) < innerHeight-len(footer) {
		lines = append(lines, "")
	}
	lines = append(lines[:min(len(lines), innerHeight-len(footer))], footer...)
	return pane(width, height, a.focus == paneList).Render(strings.Join(lines, "\n"))
}

// rowLeadWidth covers the cursor, checkbox and priority marker of a task row:
// " › [ ] !!! Title…   #tag   Due".
const rowLeadWidth = 11

// rowColumns sizes the tag and due columns to the widest visible values so
// titles get as much room as possible.
func (a App) rowColumns(now time.Time) (tagWidth, dueWidth int) {
	dueWidth = 5
	for _, task := range a.tasks {
		dueWidth = max(dueWidth, lipgloss.Width(dueLabel(task.DueAt, now)))
		if tag, ok := firstTag(task.Tags); ok {
			tagWidth = max(tagWidth, lipgloss.Width("#"+tag.Name))
		}
	}
	return min(tagWidth, 12), min(dueWidth, 9)
}

func (a App) taskRowView(task model.Task, width int, now time.Time, selected bool) []string {
	done := task.Status == model.StatusDone
	showMeta := width >= 40
	rowTagWidth, rowDueWidth := a.rowColumns(now)
	showTag := width >= 50 && rowTagWidth > 0

	cursor := "   "
	timing := a.runningTimerFor(task.ID) != nil
	active := a.isRunning(task.ID)
	switch {
	case selected && timing:
		cursor = cursorStyle.Render("›") + timerStyle().Render("▶") + " "
	case selected:
		cursor = " " + cursorStyle.Render("›") + " "
	case timing:
		cursor = " " + timerStyle().Render("▶") + " "
	}
	check := textStyle.Render("[ ]")
	marker := priorityStyle(int(task.Priority)).Render(padRight(priorityMarker(task.Priority), 3))
	titleStyle := textStyle
	if selected {
		titleStyle = brightStyle
	}
	if done {
		check = doneCheckStyle.Render("[x]")
		marker = mutedStyle.Render(padRight(priorityMarker(task.Priority), 3))
		titleStyle = doneStyle
	}
	lead := cursor + check + " " + marker + " "

	_, hasTag := firstTag(task.Tags)
	meta, tagStart := 0, 0
	if showMeta {
		meta = rowDueWidth + 2
		if showTag {
			meta += rowTagWidth + 1
		}
	}
	titleWidth := max(width-rowLeadWidth-meta-1, 4)
	tagStart = rowLeadWidth + titleWidth + 1
	if showTag && !hasTag {
		// Let tagless titles run into the empty tag column.
		titleWidth += rowTagWidth + 1
	}

	// An agent badge sits before the title and takes two columns.
	badge := agentBadge(task)
	wrapWidth := titleWidth
	if badge != "" {
		wrapWidth = max(titleWidth-2, 4)
	}
	titleLines := strings.Split(wrapText(strings.ReplaceAll(task.Title, "\n", " "), wrapWidth), "\n")
	if len(titleLines) > 2 {
		titleLines = []string{titleLines[0], truncate(strings.Join(titleLines[1:], " "), wrapWidth)}
	}
	for i, line := range titleLines {
		titleLines[i] = truncate(line, wrapWidth)
	}

	var tagText, dueText string
	if showMeta {
		if tag, ok := firstTag(task.Tags); ok && showTag {
			name := truncate("#"+tag.Name, rowTagWidth)
			if done {
				tagText = mutedStyle.Render(name)
			} else {
				tagText = tagColor(tag.Color).Render(name)
			}
		}
		due := truncate(dueLabel(task.DueAt, now), rowDueWidth)
		switch {
		case done:
			dueText = mutedStyle.Render(due)
		case isOverdue(task.DueAt, task.Status, now):
			dueText = priorityHighStyle.Render(due)
		case task.DueAt != nil && sameDay(*task.DueAt, now):
			dueText = textStyle.Render(due)
		default:
			dueText = mutedStyle.Render(due)
		}
	}

	out := make([]string, len(titleLines))
	for i, title := range titleLines {
		row := strings.Repeat(" ", rowLeadWidth)
		if i == 0 {
			row = lead
			if badge != "" {
				row += badge + " "
			}
		} else if badge != "" {
			row += "  "
		}
		row += titleStyle.Render(title)
		if i == 0 && showMeta {
			if showTag {
				row = padRight(row, tagStart) + padRight(tagText, rowTagWidth)
			}
			row = padRight(row, width-rowDueWidth-1) + padLeft(dueText, rowDueWidth)
		}
		row = padRight(row, width)
		if selected {
			row = paint(row, colorPalette.Selected)
		} else if active {
			row = paint(row, runningRowColor())
		}
		out[i] = row
	}
	return out
}

func rowIndexByID(tasks []model.Task, id int64) int {
	for i, task := range tasks {
		if task.ID == id {
			return i
		}
	}
	return 0
}

func (a App) detailView(width, height int) string {
	innerHeight := height - 2
	titleWidth := width - 4
	styledTitle := mutedStyle.Render(titleLine("No task selected", titleWidth))
	if task := a.selectedTask(); task != nil {
		styledTitle = brightStyle.Render(titleLine(task.Title, titleWidth))
	}
	body := a.viewport.View()
	lines := strings.Split(body, "\n")
	visibleHeight := max(innerHeight-2, 1)
	if len(lines) > visibleHeight {
		lines = lines[:visibleHeight]
	}
	for len(lines) < visibleHeight {
		lines = append(lines, "")
	}
	return pane(width, height, a.focus == paneDetail).Render(styledTitle + "\n\n" + strings.Join(lines, "\n"))
}

func detailContent(task model.Task, width int, now time.Time) string {
	created := task.CreatedAt.Local()
	createdText := created.Format("Jan 2")
	if created.Year() != time.Now().Year() {
		createdText = created.Format("Jan 2, 2006")
	}
	rows := []string{
		keyValue("Status", statusLabel(task.Status), width, statusForeground(task.Status)),
		keyValue("Priority", priorityLabel(task.Priority), width, priorityForeground(int(task.Priority))),
		keyValue("Due", localDue(task.DueAt), width, dueForeground(task.DueAt, task.Status)),
		keyValue("Project", task.ProjectName, width, colorPalette.Text),
		detailLabel("Tags") + styledTags(task.Tags, max(width-10, 4)),
		keyValue("Created", createdText, width, colorPalette.Muted),
	}
	if len(task.Skills) > 0 {
		rows = append(rows, keyValue("Skills", skillsText(task.Skills), width, colorPalette.Accent))
	}
	divider := faintStyle.Render(strings.Repeat("╌", max(width, 4)))
	noteBody := renderNotes(task.Notes, width)
	if strings.TrimSpace(task.Notes) == "" {
		noteBody = mutedStyle.Render("No notes")
	}
	done := 0
	for _, sub := range task.Subtasks {
		if sub.Done {
			done++
		}
	}
	subs := []string{sectionHeading("SUBTASKS", fmt.Sprintf("%d/%d", done, len(task.Subtasks)), width)}
	if len(task.Subtasks) > 0 {
		barWidth := max(width, 8)
		filled := done * barWidth / max(len(task.Subtasks), 1)
		bar := progressStyle.Render(strings.Repeat("━", filled)) +
			faintStyle.Render(strings.Repeat("━", barWidth-filled))
		subs = append(subs, bar)
	}
	for _, sub := range task.Subtasks {
		title := titleLine(sub.Title, width-4)
		if sub.Done {
			subs = append(subs, doneCheckStyle.Render("[x]")+" "+doneStyle.Render(title))
		} else {
			subs = append(subs, textStyle.Render("[ ]")+" "+textStyle.Render(title))
		}
	}
	if len(task.Subtasks) == 0 {
		subs = append(subs, mutedStyle.Render("None"))
	}
	content := append(rows, "", divider, "", agentSection(task, width), "", timeSection(task, width, now), "", headingStyle.Render("NOTES"), noteBody, "", strings.Join(subs, "\n"), "", attachmentSection(task, width))
	return lipgloss.JoinVertical(lipgloss.Left, content...)
}

// timeSection shows the running session's elapsed time and the total time
// logged on the task.
func timeSection(task model.Task, width int, now time.Time) string {
	total := task.TrackedTime(now)
	sessions := len(task.TimeEntries)
	lines := []string{sectionHeading("TIME TRACKED", formatDuration(total), width)}
	if running := task.Running(); running != nil {
		elapsed := formatClock(running.Duration(now))
		since := running.StartedAt.Local().Format("15:04")
		lines = append(lines, timerStyle().Render("▶ "+elapsed)+mutedStyle.Render("  since "+since))
	} else if task.Status != model.StatusDone {
		lines = append(lines, mutedStyle.Render("Press ")+keyStyle.Render("s")+mutedStyle.Render(" to start the timer"))
	}
	if sessions > 0 {
		label := "sessions"
		if sessions == 1 {
			label = "session"
		}
		lines = append(lines, mutedStyle.Render(fmt.Sprintf("%d %s", sessions, label)))
	}
	return strings.Join(lines, "\n")
}

func timerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(colorPalette.Low)).Bold(true)
}

// formatClock renders a running timer as H:MM:SS.
func formatClock(d time.Duration) string {
	d = d.Truncate(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%d:%02d:%02d", h, m, s)
}

// formatDuration renders a logged total compactly: 0m, 45s, 12m, 1h 05m.
func formatDuration(d time.Duration) string {
	d = d.Truncate(time.Second)
	switch {
	case d <= 0:
		return "0m"
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

func styledTags(tags []model.Tag, width int) string {
	if len(tags) == 0 {
		return mutedStyle.Render("none")
	}
	parts := make([]string, 0, len(tags))
	used := 0
	for _, tag := range tags {
		name := "#" + tag.Name
		if used+len(name) > width {
			parts = append(parts, mutedStyle.Render("…"))
			break
		}
		used += len(name) + 1
		parts = append(parts, tagColor(tag.Color).Render(name))
	}
	return strings.Join(parts, " ")
}

func sectionHeading(left, right string, width int) string {
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return headingStyle.Render(left) + strings.Repeat(" ", gap) + mutedStyle.Render(right)
}

func statusForeground(status model.Status) string {
	switch status {
	case model.StatusInProgress:
		return colorPalette.Medium
	case model.StatusDone:
		return colorPalette.Low
	default:
		return colorPalette.Info
	}
}

func priorityForeground(priority int) string {
	switch priority {
	case 1:
		return colorPalette.Low
	case 2:
		return colorPalette.Medium
	case 3:
		return colorPalette.Danger
	default:
		return colorPalette.Muted
	}
}

func dueForeground(due *time.Time, status model.Status) string {
	if isOverdue(due, status, time.Now()) {
		return colorPalette.Danger
	}
	return colorPalette.Text
}

func tagNames(tags []model.Tag) []string {
	if len(tags) == 0 {
		return []string{"none"}
	}
	out := make([]string, len(tags))
	for i, tag := range tags {
		out[i] = "#" + tag.Name
	}
	return out
}

func detailLabel(key string) string { return mutedStyle.Render(padRight(key, 10)) }

func keyValue(key, value string, width int, foreground string) string {
	valueWidth := max(width-10, 4)
	return detailLabel(key) + lipgloss.NewStyle().Foreground(c(foreground)).Render(truncate(value, valueWidth))
}

func wrapText(text string, width int) string {
	if width < 8 {
		width = 8
	}
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			if line == "" {
				line = word
			} else if utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func (a App) statusView() string {
	width := a.contentWidth()
	innerWidth := max(width-2, 4)
	stats := fmt.Sprintf("%d tasks · %d due today · %d overdue · %d done", a.stats.Total, a.stats.DueToday, a.stats.Overdue, a.stats.Done)
	mode := modeNormal.Render("NORMAL")
	if a.screen == screenForm || a.filtering || a.kanban.filtering || a.projectEdit != projectEditNone || a.picker.open || a.settings.open || a.agentDialog.open {
		mode = modeInsert.Render("INSERT")
	} else if a.helpOpen {
		mode = modeHelp.Render("HELP")
	} else if a.report.open {
		mode = modeHelp.Render("REPORT")
	} else if a.logView.open {
		mode = modeHelp.Render("LOG")
	} else if a.files.open && a.files.adding {
		mode = modeInsert.Render("INSERT")
	} else if a.files.open {
		mode = modeHelp.Render("FILES")
	} else if a.kanban.open && !a.taskDetail.open {
		mode = modeHelp.Render("KANBAN")
	}
	inlineConfirm := a.confirmText != "" && a.screen != screenForm
	priorityMessage := a.errorText != "" || (a.confirmText != "" && !inlineConfirm)
	pathText := ""
	if !priorityMessage {
		pathText = truncate(shortenHome(a.dbPath), max(innerWidth/3, 8))
	}
	available := max(innerWidth-lipgloss.Width(mode)-lipgloss.Width(pathText)-3, 8)
	message := textStyle.Render(truncate(stats, available))
	if n := len(a.running); n > 0 {
		// The most recently started timer leads; the rest are counted.
		latest := a.running[n-1]
		clock := "▶ " + formatClock(latest.entry.Duration(time.Now())) + " "
		more := ""
		if n > 1 {
			more = fmt.Sprintf(" +%d running", n-1)
		}
		title := truncate(titleLine(latest.title, 60), max(available-lipgloss.Width(clock)-lipgloss.Width(more), 4))
		message = timerStyle().Render(clock) + textStyle.Render(title) + mutedStyle.Render(more)
	}
	switch {
	case a.confirmText != "" && !inlineConfirm:
		message = errorStyle.Render(truncate(a.confirmText, available))
	case a.errorText != "":
		message = errorStyle.Render(truncate(a.errorText, available))
	case a.toast != "":
		message = toastStyle.Render(truncate(a.toast, available))
		if a.toastUndo && lipgloss.Width(a.toast)+18 <= available {
			message += "  " + mutedStyle.Render("press ") + keyStyle.Render("u") + mutedStyle.Render(" to undo")
		}
	case a.picker.open:
		message = textStyle.Render(truncate("Moving “"+titleLine(a.picker.task.Title, 40)+"”", available))
	case a.projectEdit == projectEditNew:
		message = textStyle.Render("New project")
	case a.projectEdit == projectEditRename:
		message = textStyle.Render("Rename project")
	case a.projectEdit == projectEditTag:
		message = textStyle.Render("Rename tag")
	case a.screen == screenForm:
		verb := "New task"
		if a.form.editing != 0 {
			verb = "Edit task"
		}
		message = textStyle.Render(truncate(verb+" in "+a.projectName(a.form.project), available))
	case a.helpOpen:
		message = textStyle.Render("Press ? or esc to close")
	}
	path := mutedStyle.Render(pathText)
	gap := max(innerWidth-lipgloss.Width(mode)-lipgloss.Width(message)-lipgloss.Width(path)-1, 1)
	content := " " + mode + " " + message + strings.Repeat(" ", gap) + path + " "
	return paint(padRight(content, width), colorPalette.Surface)
}

func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if rest, ok := strings.CutPrefix(path, home); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
		return "~" + rest
	}
	return path
}

func (a App) helpView() string {
	if a.helpOpen {
		return ""
	}
	width := a.contentWidth()
	line := a.helpModel.ShortHelpView(shortHelp(a.keys))
	if a.isAgents() && a.focus == paneList {
		line = a.agentsHelp()
	}
	if a.focus == paneSidebar {
		line = a.helpModel.ShortHelpView(sidebarHelp(a.keys, a.sidebarTag >= 0, a.project))
	}
	if a.projectEdit != projectEditNone {
		line = hint([2]string{"enter", "save"}, [2]string{"esc", "cancel"})
	}
	if a.settings.open {
		line = hint([2]string{"tab", "next field"}, [2]string{"ctrl+o", "browse folders"}, [2]string{"ctrl+s", "save"}, [2]string{"esc", "cancel"})
	}
	if a.settings.browser.open {
		line = hint([2]string{"type", "filter"}, [2]string{"enter/→", "open"}, [2]string{"←", "up"}, [2]string{"~", "home"}, [2]string{"ctrl+s", "choose"}, [2]string{"esc", "back"})
	}
	if a.agentDialog.open && a.agentDialog.answer != nil {
		tail := [][2]string{{"esc", "close"}}
		if len(a.agentDialog.options) > 0 {
			tail = [][2]string{{"ctrl+x", "stop agent"}, {"esc", "close"}}
		}
		switch {
		case a.agentDialog.answer.question.Kind == model.QuestionApproval:
			line = hint(append([][2]string{{"y", "allow"}, {"n", "deny"}, {"↑/↓", "choose"}, {"enter", "send"}}, tail...)...)
		case len(a.agentDialog.answer.question.Choices()) > 0:
			line = hint(append([][2]string{{"↑/↓", "choose"}, {"1-9", "pick"}, {"type", "own answer"}, {"enter", "send"}}, tail...)...)
		default:
			line = hint(append([][2]string{{"type", "answer"}, {"enter", "send"}}, tail...)...)
		}
	} else if a.agentDialog.open {
		line = hint([2]string{"↑/↓", "choose"}, [2]string{"enter", "confirm"}, [2]string{"s", "skills"}, [2]string{"esc", "cancel"})
		if a.agentDialog.skillPick.open {
			line = hint([2]string{"↑/↓", "choose"}, [2]string{"enter/space", "toggle"}, [2]string{"type", "to filter"}, [2]string{"esc", "done"})
		}
	}
	if a.picker.open {
		line = hint(
			[2]string{"↑/↓", "choose"},
			[2]string{"enter", "move"},
			[2]string{"type", "to filter"},
			[2]string{"esc", "cancel"},
		)
	}
	if a.screen == screenForm && a.form.skillPick.open {
		line = hint(
			[2]string{"↑/↓", "choose"},
			[2]string{"enter/space", "toggle"},
			[2]string{"type", "to filter"},
			[2]string{"esc", "done"},
		)
	} else if a.screen == screenForm && a.calendar.open {
		line = hint(
			[2]string{"←→↑↓", "day"},
			[2]string{"[ ]", "month"},
			[2]string{"tab", "time"},
			[2]string{"t", "today"},
			[2]string{"enter", "set"},
			[2]string{"⌫", "clear"},
			[2]string{"esc", "back"},
		)
	} else if a.screen == screenForm && a.form.field == formSkills {
		line = hint(
			[2]string{"enter", "pick skills"},
			[2]string{"⌫", "remove last"},
			[2]string{"tab", "next field"},
			[2]string{"ctrl+s", "save"},
			[2]string{"esc", "cancel"},
		)
	} else if a.screen == screenForm && a.form.field == formDue {
		line = hint(
			[2]string{"enter", "calendar"},
			[2]string{"tab", "next field"},
			[2]string{"shift+tab", "previous"},
			[2]string{"ctrl+s", "save"},
			[2]string{"esc", "cancel"},
		)
	} else if a.screen == screenForm {
		line = hint(
			[2]string{"tab", "next field"},
			[2]string{"shift+tab", "previous"},
			[2]string{"←/→", "change option"},
			[2]string{"ctrl+s", "save"},
			[2]string{"esc", "cancel"},
		)
	}
	return padRight(lipgloss.NewStyle().MaxWidth(width).Render(line), width)
}

func utf8Width(value string) int { return lipgloss.Width(value) }
