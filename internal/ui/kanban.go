package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

var kanbanColumnStatuses = [3]model.Status{
	model.StatusTodo,
	model.StatusInProgress,
	model.StatusDone,
}

type kanbanDueFilter int

const (
	kanbanDueAll kanbanDueFilter = iota
	kanbanDueOverdue
	kanbanDueToday
	kanbanDueUpcoming
	kanbanDueCount
)

func (d kanbanDueFilter) label() string {
	switch d {
	case kanbanDueOverdue:
		return "Overdue"
	case kanbanDueToday:
		return "Today"
	case kanbanDueUpcoming:
		return "Upcoming"
	default:
		return "All"
	}
}

// kanbanScreen holds the state for the full-window TUI Kanban board.
type kanbanScreen struct {
	open        bool
	col         int // 0=todo, 1=in_progress, 2=done
	selected    [3]int
	offset      [3]int
	projectID   int64 // 0 = all projects
	priority    int   // -1 = all, 0..3 = model.Priority
	due         kanbanDueFilter
	tag         string
	query       string
	sort        store.Sort
	filtering   bool
	filterTag   bool
	filterInput textinput.Model
	followID    int64 // task ID to keep selected after reload/move
}

func newKanbanScreen() kanbanScreen {
	input := textinput.New()
	input.Placeholder = "filter board…"
	input.Prompt = "/"
	return kanbanScreen{
		priority:    -1,
		sort:        store.SortDue,
		filterInput: input,
	}
}

func (a App) openKanban(projectID int64) (tea.Model, tea.Cmd) {
	if !a.kanban.open {
		if a.kanban.sort == "" {
			a.kanban = newKanbanScreen()
		}
		a.kanban.open = true
		a.kanban.projectID = projectID
		a.kanban.filtering = false
		a.kanban.filterInput.Blur()
		a.errorText = ""
	}
	return a, loadSnapshot(a.currentFilter())
}

func (a App) closeKanban() (tea.Model, tea.Cmd) {
	if !a.kanban.open {
		return a, nil
	}
	a.kanban.open = false
	a.kanban.filtering = false
	a.kanban.filterInput.Blur()
	a.errorText = ""
	return a, loadSnapshot(a.currentFilter())
}

// kanbanColumns partitions a.tasks into [To do, In progress, Done] with
// active board priority/due filters applied.
func (a App) kanbanColumns(now time.Time) [3][]model.Task {
	var cols [3][]model.Task
	for _, task := range a.tasks {
		if a.kanban.priority >= 0 && int(task.Priority) != a.kanban.priority {
			continue
		}
		if !matchesKanbanDue(task, a.kanban.due, now) {
			continue
		}
		switch task.Status {
		case model.StatusInProgress:
			cols[1] = append(cols[1], task)
		case model.StatusDone:
			cols[2] = append(cols[2], task)
		default:
			cols[0] = append(cols[0], task)
		}
	}
	// Default sort places the most recently completed tasks at the top of Done.
	if a.kanban.sort == "" || a.kanban.sort == store.SortDue {
		sort.SliceStable(cols[2], func(i, j int) bool {
			ti := cols[2][i].UpdatedAt
			if cols[2][i].CompletedAt != nil {
				ti = *cols[2][i].CompletedAt
			}
			tj := cols[2][j].UpdatedAt
			if cols[2][j].CompletedAt != nil {
				tj = *cols[2][j].CompletedAt
			}
			if !ti.Equal(tj) {
				return ti.After(tj)
			}
			return cols[2][i].ID > cols[2][j].ID
		})
	}
	return cols
}

func matchesKanbanDue(task model.Task, filter kanbanDueFilter, now time.Time) bool {
	switch filter {
	case kanbanDueOverdue:
		return isOverdue(task.DueAt, task.Status, now)
	case kanbanDueToday:
		return task.DueAt != nil && task.Status != model.StatusDone && sameDay(task.DueAt.Local(), now)
	case kanbanDueUpcoming:
		return task.DueAt != nil && task.Status != model.StatusDone && !isOverdue(task.DueAt, task.Status, now) && !sameDay(task.DueAt.Local(), now)
	default:
		return true
	}
}

func (a App) kanbanSelectedTask() *model.Task {
	if !a.kanban.open {
		return nil
	}
	cols := a.kanbanColumns(time.Now())
	col := clamp(a.kanban.col, 0, 2)
	list := cols[col]
	if len(list) == 0 {
		return nil
	}
	idx := clamp(a.kanban.selected[col], 0, len(list)-1)
	task := list[idx]
	return &task
}

func (a *App) syncKanbanSelection() {
	if !a.kanban.open {
		return
	}
	if a.kanban.projectID != 0 {
		found := false
		for _, p := range a.projects {
			if p.ID == a.kanban.projectID {
				found = true
				break
			}
		}
		if !found {
			a.kanban.projectID = 0
		}
	}
	cols := a.kanbanColumns(time.Now())
	if a.kanban.followID != 0 {
		for c := 0; c < 3; c++ {
			for i, t := range cols[c] {
				if t.ID == a.kanban.followID {
					a.kanban.col = c
					a.kanban.selected[c] = i
					a.kanban.followID = 0
					goto clampAll
				}
			}
		}
		a.kanban.followID = 0
	}
clampAll:
	for c := 0; c < 3; c++ {
		a.kanban.selected[c] = clamp(a.kanban.selected[c], 0, max(len(cols[c])-1, 0))
		a.kanban.offset[c] = clamp(a.kanban.offset[c], 0, max(len(cols[c])-1, 0))
	}
}

func (a App) kanbanHasFilters() bool {
	return a.kanban.projectID != 0 || a.kanban.priority >= 0 || a.kanban.due != kanbanDueAll || a.kanban.tag != "" || a.kanban.query != ""
}

func (a App) kanbanProjectName() string {
	if a.kanban.projectID == 0 {
		return "All"
	}
	for _, p := range a.projects {
		if p.ID == a.kanban.projectID {
			return p.Name
		}
	}
	return "All"
}

func (a App) kanbanPriorityName() string {
	if a.kanban.priority < 0 {
		return "All"
	}
	switch model.Priority(a.kanban.priority) {
	case model.PriorityHigh:
		return "High"
	case model.PriorityMedium:
		return "Medium"
	case model.PriorityLow:
		return "Low"
	default:
		return "None"
	}
}

func (a App) kanbanActiveProjectForNew() string {
	if a.kanban.projectID != 0 {
		for _, p := range a.projects {
			if p.ID == a.kanban.projectID {
				return p.Name
			}
		}
	}
	if len(a.projects) > 0 {
		return a.projects[0].Name
	}
	return ""
}

// kanbanMoveSelected moves the currently selected card one column left (-1) or right (+1).
func (a App) kanbanMoveSelected(delta int) (tea.Model, tea.Cmd) {
	task := a.kanbanSelectedTask()
	if task == nil {
		a.errorText = "No task selected in this column; press a to add one"
		return a, nil
	}
	cur := clamp(a.kanban.col, 0, 2)
	next := clamp(cur+delta, 0, 2)
	if next == cur {
		return a, nil
	}
	target := kanbanColumnStatuses[next]
	a.kanban.col = next
	a.kanban.followID = task.ID
	id, before, dbPath := task.ID, task.Clone(), a.dbPath
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var stoppedAgent string
		if target == model.StatusTodo || target == model.StatusDone {
			if before.Running() != nil || (before.AgentRun != nil && before.AgentRun.Status.Active()) {
				name, err := agent.StopTask(ctx, currentStore, id, stopAgentRun)
				if err != nil {
					return errorMsg{err}
				}
				stoppedAgent = name
			}
		}
		if err := currentStore.SetStatus(ctx, id, target); err != nil {
			return errorMsg{err}
		}
		msg := "✓ Moved “" + titleLine(before.Title, 38) + "” to " + kanbanStatusTitle(target)
		if target == model.StatusDone {
			msg = "✓ Marked “" + titleLine(before.Title, 38) + "” done"
		}
		if stoppedAgent != "" {
			msg += " · stopped " + stoppedAgent
		}
		var errText string
		if target == model.StatusInProgress && before.PendingAgent != "" {
			name, err := agent.StartPending(ctx, currentStore, dbPath, id, startAgentRun)
			if err != nil {
				errText = "Moved to In progress, but " + name + " didn't start: " + err.Error()
			} else if name != "" {
				session := model.SessionSeparate
				if project, perr := currentStore.ProjectByID(ctx, before.ProjectID); perr == nil {
					session = project.AgentSession
				}
				msg += " · ▶ " + name + " is working on it (" + sessionLabel(session) + ")"
			}
		}
		return actionDoneMsg{
			message: msg,
			undo:    UndoAction{Kind: "status", Before: before, Label: before.Title},
			err:     errText,
		}
	}
}

func kanbanStatusTitle(s model.Status) string {
	switch s {
	case model.StatusInProgress:
		return "In progress"
	case model.StatusDone:
		return "Done"
	default:
		return "To do"
	}
}

func (a App) updateKanbanFilter(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.kanban.filtering = false
		a.kanban.filterInput.Blur()
		if a.kanban.filterTag {
			a.kanban.tag = ""
		} else {
			a.kanban.query = ""
		}
		return a, loadSnapshot(a.currentFilter())
	case "enter":
		a.kanban.filtering = false
		a.kanban.filterInput.Blur()
		value := strings.TrimSpace(a.kanban.filterInput.Value())
		if a.kanban.filterTag {
			a.kanban.tag = strings.TrimPrefix(value, "#")
		} else {
			a.kanban.query = value
		}
		return a, loadSnapshot(a.currentFilter())
	}
	var cmd tea.Cmd
	a.kanban.filterInput, cmd = a.kanban.filterInput.Update(msg)
	value := strings.TrimSpace(a.kanban.filterInput.Value())
	if a.kanban.filterTag {
		a.kanban.tag = strings.TrimPrefix(value, "#")
	} else {
		a.kanban.query = value
	}
	return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))
}

func (a App) updateKanbanKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if a.kanban.filtering {
		return a.updateKanbanFilter(msg)
	}
	cols := a.kanbanColumns(time.Now())
	col := clamp(a.kanban.col, 0, 2)
	list := cols[col]

	switch msg.String() {
	case "esc", "b":
		if a.kanban.query != "" {
			a.kanban.query = ""
			return a, loadSnapshot(a.currentFilter())
		}
		if a.kanban.tag != "" {
			a.kanban.tag = ""
			return a, loadSnapshot(a.currentFilter())
		}
		return a.closeKanban()
	case "left", "h":
		a.kanban.col = clamp(col-1, 0, 2)
		return a, nil
	case "right", "l":
		a.kanban.col = clamp(col+1, 0, 2)
		return a, nil
	case "1":
		a.kanban.col = 0
		return a, nil
	case "2":
		a.kanban.col = 1
		return a, nil
	case "3":
		a.kanban.col = 2
		return a, nil
	case "shift+left", "[", "<":
		return a.kanbanMoveSelected(-1)
	case "shift+right", "]", ">":
		return a.kanbanMoveSelected(1)
	case "P":
		// Cycle project filter: All -> project[0] -> ... -> All.
		if len(a.projects) == 0 {
			return a, nil
		}
		if a.kanban.projectID == 0 {
			a.kanban.projectID = a.projects[0].ID
		} else {
			idx := -1
			for i, p := range a.projects {
				if p.ID == a.kanban.projectID {
					idx = i
					break
				}
			}
			if idx < 0 || idx+1 >= len(a.projects) {
				a.kanban.projectID = 0
			} else {
				a.kanban.projectID = a.projects[idx+1].ID
			}
		}
		return a, loadSnapshot(a.currentFilter())
	case "F":
		// Cycle priority filter: All (-1) -> High (3) -> Medium (2) -> Low (1) -> None (0) -> All.
		order := []int{-1, int(model.PriorityHigh), int(model.PriorityMedium), int(model.PriorityLow), int(model.PriorityNone)}
		next := order[0]
		for i, v := range order {
			if v == a.kanban.priority {
				next = order[(i+1)%len(order)]
				break
			}
		}
		a.kanban.priority = next
		a.syncKanbanSelection()
		return a, nil
	case "D":
		a.kanban.due = (a.kanban.due + 1) % kanbanDueCount
		a.syncKanbanSelection()
		return a, nil
	case "c":
		if a.kanbanHasFilters() {
			a.kanban.projectID = 0
			a.kanban.priority = -1
			a.kanban.due = kanbanDueAll
			a.kanban.tag = ""
			a.kanban.query = ""
			return a, loadSnapshot(a.currentFilter())
		}
		return a, nil
	}

	switch {
	case key.Matches(msg, a.keys.Help):
		a.helpOpen = true
		return a, nil
	case msg.String() == "U" && a.upd.release != nil:
		a.upd.open = true
		return a, nil
	case key.Matches(msg, a.keys.Up):
		if len(list) > 0 {
			a.kanban.selected[col] = clamp(a.kanban.selected[col]-1, 0, len(list)-1)
		}
		return a, nil
	case key.Matches(msg, a.keys.Down):
		if len(list) > 0 {
			a.kanban.selected[col] = clamp(a.kanban.selected[col]+1, 0, len(list)-1)
		}
		return a, nil
	case key.Matches(msg, a.keys.Top):
		a.kanban.selected[col] = 0
		return a, nil
	case key.Matches(msg, a.keys.Bottom):
		a.kanban.selected[col] = max(len(list)-1, 0)
		return a, nil
	case key.Matches(msg, a.keys.Filter):
		a.kanban.filtering, a.kanban.filterTag = true, false
		a.kanban.filterInput.Prompt = "/ "
		a.kanban.filterInput.Placeholder = "search cards…"
		a.kanban.filterInput.SetValue(a.kanban.query)
		a.kanban.filterInput.Focus()
		return a, textinput.Blink
	case key.Matches(msg, a.keys.TagFilter):
		a.kanban.filtering, a.kanban.filterTag = true, true
		a.kanban.filterInput.Prompt = "# "
		a.kanban.filterInput.Placeholder = "tag name…"
		a.kanban.filterInput.SetValue(a.kanban.tag)
		a.kanban.filterInput.Focus()
		return a, textinput.Blink
	case key.Matches(msg, a.keys.Sort):
		order := []store.Sort{store.SortDue, store.SortPriority, store.SortCreated, store.SortTitle}
		next := order[0]
		for i, s := range order {
			if s == a.kanban.sort {
				next = order[(i+1)%len(order)]
				break
			}
		}
		a.kanban.sort = next
		return a, tea.Batch(a.showToast("Sorted by "+string(next)), loadSnapshot(a.currentFilter()))
	case key.Matches(msg, a.keys.Add):
		a.screen = screenForm
		a.form.loadNewWithStatus(a.kanbanActiveProjectForNew(), kanbanColumnStatuses[col], a.projects)
		if a.kanban.tag != "" {
			a.form.tags.SetValue("#" + a.kanban.tag)
		}
		if a.kanban.priority > 0 {
			a.form.priority = a.kanban.priority
		}
		a.form.setSize(a.formWidth(), a.height)
		return a, nil
	case key.Matches(msg, a.keys.Report):
		return a.openReport()
	case key.Matches(msg, a.keys.Undo):
		return a.undo()
	case key.Matches(msg, a.keys.Enter):
		if task := a.kanbanSelectedTask(); task != nil {
			return a.openTaskDetail(*task)
		}
		return a, nil
	case key.Matches(msg, a.keys.Edit):
		if task := a.kanbanSelectedTask(); task != nil {
			a.kanban.followID = task.ID
			a.screen = screenForm
			a.form.load(*task, a.projects)
			a.form.setSize(a.formWidth(), a.height)
		}
		return a, nil
	case key.Matches(msg, a.keys.Toggle, a.keys.Space):
		if task := a.kanbanSelectedTask(); task != nil {
			a.kanban.followID = task.ID
			return a.toggleSelected()
		}
		return a, nil
	case key.Matches(msg, a.keys.Timer):
		if task := a.kanbanSelectedTask(); task != nil {
			a.kanban.followID = task.ID
			return a.toggleTimer()
		}
		return a, nil
	case key.Matches(msg, a.keys.Priority):
		if task := a.kanbanSelectedTask(); task != nil {
			a.kanban.followID = task.ID
			return a.cyclePriority()
		}
		return a, nil
	case key.Matches(msg, a.keys.Move):
		return a.openPicker()
	case key.Matches(msg, a.keys.Agent):
		return a.openAgentDialog()
	case key.Matches(msg, a.keys.AgentLog):
		return a.openLogViewer()
	case key.Matches(msg, a.keys.Files):
		return a.openFiles()
	case key.Matches(msg, a.keys.Delete):
		return a.confirmDelete()
	}
	return a, nil
}

// kanbanGeometry computes column widths and height for the Kanban board.
func (a App) kanbanGeometry() (colWidths [3]int, boardHeight int, tabbed bool) {
	width := a.contentWidth()
	// Lines inside frame: header (1) + filterBar (1) + board + status (1) + hints (1).
	boardHeight = max(a.height-4-2*a.verticalMargin(), 4)
	if width < 72 {
		colWidths[0], colWidths[1], colWidths[2] = width, width, width
		return colWidths, boardHeight, true
	}
	avail := width - 2 // two 1-col spacers between the 3 columns
	base := avail / 3
	rem := avail % 3
	for i := 0; i < 3; i++ {
		colWidths[i] = base
		if i < rem {
			colWidths[i]++
		}
	}
	return colWidths, boardHeight, false
}

func (a App) kanbanColumnAtX(x int) int {
	colWidths, _, tabbed := a.kanbanGeometry()
	if tabbed {
		return clamp(a.kanban.col, 0, 2)
	}
	left := a.horizontalMargin()
	for c := 0; c < 3; c++ {
		if x >= left && x < left+colWidths[c] {
			return c
		}
		left += colWidths[c] + 1
	}
	return -1
}

func (a App) updateKanbanMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	m := msg.Mouse()
	marginX := a.horizontalMargin()
	headerY := a.verticalMargin()
	boardTopY := headerY + 2
	_, boardHeight, tabbed := a.kanbanGeometry()
	now := time.Now()
	cols := a.kanbanColumns(now)

	switch msg.(type) {
	case tea.MouseClickMsg:
		if m.Button != tea.MouseLeft {
			return a, nil
		}
		// Clicking "← Home" in the header closes Kanban.
		if m.Y == headerY && m.X >= marginX && m.X < marginX+24 {
			return a.closeKanban()
		}
		if m.Y < boardTopY || m.Y >= boardTopY+boardHeight {
			return a, nil
		}
		if tabbed && m.Y == boardTopY {
			// Tab row on narrow terminals: divide width evenly into 3 clickable tabs.
			tabW := max(a.contentWidth()/3, 1)
			a.kanban.col = clamp((m.X-marginX)/tabW, 0, 2)
			return a, nil
		}
		col := a.kanbanColumnAtX(m.X)
		if col < 0 {
			return a, nil
		}
		list := cols[col]
		if len(list) == 0 {
			a.kanban.col = col
			return a, nil
		}
		// Calculate which card was clicked inside the column pane.
		paneTop := boardTopY
		paneH := boardHeight
		if tabbed {
			paneTop++
			paneH = max(boardHeight-1, 3)
		}
		// pane has 1 top border + 2 header lines (title + divider).
		cardsStartY := paneTop + 3
		innerY := m.Y - cardsStartY
		if innerY < 0 {
			a.kanban.col = col
			return a, nil
		}
		visible, offset := kanbanWindow(len(list), a.kanban.selected[col], max(paneH-4, 1))
		cardSlot := innerY / 3 // 2 lines per card + 1 separator line
		idx := offset + cardSlot
		if cardSlot >= 0 && cardSlot < visible && idx < len(list) {
			wasSelected := a.kanban.col == col && a.kanban.selected[col] == idx
			a.kanban.col = col
			a.kanban.selected[col] = idx
			if wasSelected {
				return a.openTaskDetail(list[idx])
			}
		} else {
			a.kanban.col = col
		}
	case tea.MouseWheelMsg:
		col := a.kanbanColumnAtX(m.X)
		if col < 0 {
			col = clamp(a.kanban.col, 0, 2)
		}
		list := cols[col]
		if len(list) == 0 {
			return a, nil
		}
		a.kanban.col = col
		if m.Button == tea.MouseWheelUp {
			a.kanban.selected[col] = clamp(a.kanban.selected[col]-1, 0, len(list)-1)
		} else if m.Button == tea.MouseWheelDown {
			a.kanban.selected[col] = clamp(a.kanban.selected[col]+1, 0, len(list)-1)
		}
	}
	return a, nil
}

// kanbanWindow computes how many 2-line cards fit in space lines (separated by
// 1-line borders) and the top index keeping selected in view.
func kanbanWindow(total, selected, space int) (visible, offset int) {
	if total == 0 {
		return 0, 0
	}
	// k cards take 2*k + (k-1) = 3*k - 1 lines.
	visible = max((space+1)/3, 1)
	if visible > total {
		visible = total
	}
	selected = clamp(selected, 0, total-1)
	offset = clamp(selected-visible+1, 0, max(total-visible, 0))
	return visible, offset
}

func (a App) kanbanScreen() string {
	width := a.contentWidth()
	now := time.Now()
	cols := a.kanbanColumns(now)
	totalVisible := len(cols[0]) + len(cols[1]) + len(cols[2])
	donePct := 0
	if totalVisible > 0 {
		donePct = len(cols[2]) * 100 / totalVisible
	}

	// Line 1: Header
	backLabel := mutedStyle.Render("← Home")
	title := brightStyle.Render("Kanban board")
	summaryText := fmt.Sprintf("%d tasks · %d%% done", totalVisible, donePct)
	if totalVisible == 1 {
		summaryText = fmt.Sprintf("1 task · %d%% done", donePct)
	}
	right := mutedStyle.Render(summaryText)
	headerLeft := badgeStyle.Render(AppName) + "  " + backLabel + "  " + title
	gap := max(width-lipgloss.Width(headerLeft)-lipgloss.Width(right), 1)
	header := padRight(lipgloss.NewStyle().MaxWidth(width).Render(headerLeft+strings.Repeat(" ", gap)+right), width)

	// Line 2: Filter bar (or inline filter input)
	filterBar := a.kanbanFilterBar(width)

	// Body: 3 columns (or tabbed single column on narrow terminals)
	colWidths, boardHeight, tabbed := a.kanbanGeometry()
	var body string
	if tabbed {
		tabLine := a.kanbanTabLine(cols, width)
		paneH := max(boardHeight-1, 3)
		active := clamp(a.kanban.col, 0, 2)
		body = tabLine + "\n" + a.kanbanColumnView(active, cols[active], colWidths[active], paneH, now)
	} else {
		panes := []string{
			a.kanbanColumnView(0, cols[0], colWidths[0], boardHeight, now),
			paneSpacer(boardHeight),
			a.kanbanColumnView(1, cols[1], colWidths[1], boardHeight, now),
			paneSpacer(boardHeight),
			a.kanbanColumnView(2, cols[2], colWidths[2], boardHeight, now),
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, panes...)
	}

	hints := a.kanbanHelpView(width)
	return a.frame(strings.Join([]string{header, filterBar, body, a.statusView(), hints}, "\n"))
}

func (a App) kanbanFilterBar(width int) string {
	if a.kanban.filtering {
		input := a.kanban.filterInput
		input.SetWidth(max(width-16, 10))
		line := accentStyle.Render("FILTER ") + input.View() + mutedStyle.Render("  enter apply · esc clear")
		return padRight(lipgloss.NewStyle().MaxWidth(width).Render(line), width)
	}
	pill := func(k, label, val string, active bool) string {
		vStyle := textStyle
		if active {
			vStyle = accentStyle.Bold(true)
		}
		return keyStyle.Render(k) + mutedStyle.Render(" "+label+": ") + vStyle.Render(val)
	}
	parts := []string{
		pill("P", "Project", truncate(a.kanbanProjectName(), 16), a.kanban.projectID != 0),
		pill("F", "Priority", a.kanbanPriorityName(), a.kanban.priority >= 0),
		pill("D", "Due", a.kanban.due.label(), a.kanban.due != kanbanDueAll),
		pill("o", "Sort", string(a.kanban.sort), false),
	}
	if a.kanban.tag != "" {
		parts = append(parts, accentStyle.Bold(true).Render("#"+a.kanban.tag))
	}
	if a.kanban.query != "" {
		parts = append(parts, accentStyle.Bold(true).Render("/ "+truncate(a.kanban.query, 18)))
	}
	if a.kanbanHasFilters() {
		parts = append(parts, keyStyle.Render("c")+mutedStyle.Render(" clear"))
	}
	line := strings.Join(parts, mutedStyle.Render("  ·  "))
	return padRight(lipgloss.NewStyle().MaxWidth(width).Render(line), width)
}

func (a App) kanbanTabLine(cols [3][]model.Task, width int) string {
	labels := [3]string{
		fmt.Sprintf("○ TO DO (%d)", len(cols[0])),
		fmt.Sprintf("● IN PROGRESS (%d)", len(cols[1])),
		fmt.Sprintf("✓ DONE (%d)", len(cols[2])),
	}
	parts := make([]string, 3)
	for i, lbl := range labels {
		if i == a.kanban.col {
			parts[i] = tabActiveStyle.Render(lbl)
		} else {
			parts[i] = tabStyle.Render(lbl)
		}
	}
	line := strings.Join(parts, mutedStyle.Render("   "))
	return padRight(lipgloss.NewStyle().MaxWidth(width).Render(line), width)
}

func (a App) kanbanColumnView(colIdx int, tasks []model.Task, width, height int, now time.Time) string {
	innerWidth := max(width-4, 8)
	innerHeight := max(height-2, 2)
	focused := a.kanban.col == colIdx

	type colMeta struct {
		icon  string
		title string
		color string
	}
	metas := [3]colMeta{
		{"○", "TO DO", colorPalette.Muted},
		{"●", "IN PROGRESS", colorPalette.Accent},
		{"✓", "DONE", colorPalette.Low},
	}
	meta := metas[colIdx]

	dot := lipgloss.NewStyle().Foreground(c(meta.color)).Bold(true).Render(meta.icon)
	nameStyle := headingStyle
	if focused {
		nameStyle = brightStyle
	}
	leftHead := dot + " " + nameStyle.Render(meta.title) + " " + mutedStyle.Render(fmt.Sprintf("(%d)", len(tasks)))

	// Reserve 2 lines for header + rule inside the pane.
	cardSpace := max(innerHeight-2, 1)
	visible, offset := kanbanWindow(len(tasks), a.kanban.selected[colIdx], cardSpace)

	rightHead := ""
	if len(tasks) > visible {
		rightHead = mutedStyle.Render(fmt.Sprintf("%d–%d/%d", offset+1, offset+visible, len(tasks)))
	}
	headGap := max(innerWidth-lipgloss.Width(leftHead)-lipgloss.Width(rightHead), 1)
	headLine := lipgloss.NewStyle().MaxWidth(innerWidth).Render(leftHead + strings.Repeat(" ", headGap) + rightHead)
	ruleLine := faintStyle.Render(strings.Repeat("─", innerWidth))

	lines := []string{headLine, ruleLine}
	if len(tasks) == 0 {
		emptyMsg := "No tasks"
		if a.kanbanHasFilters() {
			emptyMsg = "No matches"
		}
		lines = append(lines, mutedStyle.Render(truncate(emptyMsg, innerWidth)))
		if focused {
			lines = append(lines, faintStyle.Render(truncate("Press a to add", innerWidth)))
		}
	} else {
		sep := rowBorderStyle.Render(strings.Repeat("─", innerWidth))
		end := min(offset+visible, len(tasks))
		for i := offset; i < end; i++ {
			if i > offset {
				lines = append(lines, sep)
			}
			selected := focused && i == clamp(a.kanban.selected[colIdx], 0, len(tasks)-1)
			cardLines := a.kanbanCardLines(tasks[i], innerWidth, now, selected)
			lines = append(lines, cardLines...)
		}
	}

	lines = fitLines(lines, innerWidth, innerHeight)
	return pane(width, height, focused).Render(strings.Join(lines, "\n"))
}

func (a App) kanbanCardLines(task model.Task, width int, now time.Time, selected bool) []string {
	// Line 1: cursor + priority marker + title
	cursor := "  "
	if selected {
		cursor = cursorStyle.Render("▸ ")
	}
	pri := ""
	if task.Priority != model.PriorityNone {
		pri = priorityStyle(int(task.Priority)).Render(priorityMarker(task.Priority)) + " "
	}
	titleBudget := max(width-lipgloss.Width(cursor)-lipgloss.Width(pri), 4)
	tStyle := textStyle
	if selected {
		tStyle = brightStyle
	}
	if task.Status == model.StatusDone {
		tStyle = doneStyle
	}
	line1 := cursor + pri + tStyle.Render(titleLine(task.Title, titleBudget))
	line1 = padRight(ansi.Truncate(line1, width, "…"), width)

	// Line 2: metadata strip (project, due, subtasks, timer/agent, first tag)
	var meta []string
	if a.kanban.projectID == 0 && task.ProjectName != "" {
		meta = append(meta, mutedStyle.Render(truncate(task.ProjectName, 12)))
	}
	if task.DueAt != nil {
		dStyle := lipgloss.NewStyle().Foreground(c(dueForeground(task.DueAt, task.Status)))
		meta = append(meta, dStyle.Render(dueLabel(task.DueAt, now)))
	}
	if len(task.Subtasks) > 0 {
		done := 0
		for _, s := range task.Subtasks {
			if s.Done {
				done++
			}
		}
		meta = append(meta, progressStyle.Render(fmt.Sprintf("✓%d/%d", done, len(task.Subtasks))))
	}
	if running := task.Running(); running != nil {
		meta = append(meta, timerStyle().Render("▶"+formatClock(task.TrackedTime(now))))
	} else if tracked := task.TrackedTime(now); tracked >= time.Second {
		meta = append(meta, mutedStyle.Render("⏱"+formatDuration(tracked)))
	}
	if task.Question != nil {
		meta = append(meta, lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("? needs you"))
	} else if agentBadge := runningAgentName(task); agentBadge != "" {
		meta = append(meta, agentBadge)
	} else if task.PendingAgent != "" && task.Status != model.StatusDone {
		meta = append(meta, accentStyle.Render("◇"+agent.Name(task.PendingAgent)))
	}
	if tag, ok := firstTag(task.Tags); ok {
		meta = append(meta, tagColor(tag.Color).Render("#"+truncate(tag.Name, 10)))
	}
	line2 := "  " + strings.Join(meta, mutedStyle.Render(" · "))
	if len(meta) == 0 {
		line2 = ""
	}
	line2 = padRight(ansi.Truncate(line2, width, "…"), width)

	if selected {
		line1 = paint(line1, colorPalette.Selected)
		line2 = paint(line2, colorPalette.Selected)
	}
	return []string{line1, line2}
}

func (a App) kanbanHelpView(width int) string {
	hints := hint(
		[2]string{"←/→", "column"},
		[2]string{"↑/↓", "card"},
		[2]string{"[/]", "move card"},
		[2]string{"enter", "details"},
		[2]string{"a", "add"},
		[2]string{"s", "timer"},
		[2]string{"A", "agent"},
		[2]string{"P", "project"},
		[2]string{"/", "search"},
		[2]string{"esc", "home"},
	)
	return padRight(lipgloss.NewStyle().MaxWidth(width).Render(hints), width)
}
