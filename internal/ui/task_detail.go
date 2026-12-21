package ui

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

type taskDetailPane int

const (
	taskDetailLeft taskDetailPane = iota
	taskDetailRight
)

// taskDetailScreen shows one task full screen in two columns: all task
// details on the left and the realtime agent output stream on the right.
type taskDetailScreen struct {
	open       bool
	taskID     int64
	task       model.Task
	focus      taskDetailPane
	leftVP     viewport.Model
	rightVP    viewport.Model
	logRunID   int64
	logLoaded  bool
	logContent string

	// Conversation mode: chatOpen shows the conversation with an agent in
	// the right column instead of the agent stream; typing sends keys to
	// the message box.
	chatOpen       bool
	typing         bool
	chatInput      textarea.Model
	chat           []model.ChatMessage
	chatLoaded     bool
	chatErr        string
	chatAgent      string // who a new conversation would be with
	chatSending    bool
	chatDraft      string // the message being sent, restored if it fails
	chatClearArmed bool
}

type taskDetailLogMsg struct {
	runID   int64
	content string
	err     error
}

type taskDetailTaskMsg struct {
	task model.Task
	err  error
}

func (a App) openTaskDetail(task model.Task) (tea.Model, tea.Cmd) {
	leftVP := viewport.New()
	leftVP.SoftWrap = true
	rightVP := viewport.New()
	rightVP.SoftWrap = true
	focus := taskDetailLeft
	if task.AgentRun != nil {
		focus = taskDetailRight
	}
	a.taskDetail = taskDetailScreen{
		open:      true,
		taskID:    task.ID,
		task:      task,
		focus:     focus,
		leftVP:    leftVP,
		rightVP:   rightVP,
		chatInput: newChatInput(),
	}
	a.errorText = ""
	a.sizeTaskDetail()
	a.refreshTaskDetailContent()
	cmds := []tea.Cmd{loadChat(task.ID)}
	if task.AgentRun != nil {
		cmds = append(cmds, loadTaskDetailLog(*task.AgentRun))
	}
	return a, tea.Batch(cmds...)
}

func (a *App) closeTaskDetail() {
	a.taskDetail = taskDetailScreen{}
}

func loadTaskDetailLog(run model.AgentRun) tea.Cmd {
	return func() tea.Msg {
		content, err := agent.ReadLogTail(run.LogPath, logTailBytes)
		return taskDetailLogMsg{runID: run.ID, content: content, err: err}
	}
}

func loadTaskDetailByID(taskID int64) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		task, err := currentStore.Task(ctx, taskID)
		return taskDetailTaskMsg{task: task, err: err}
	}
}

func (a App) taskDetailGeometry() (leftW, rightW, leftH, rightH int, stacked bool) {
	width := a.contentWidth()
	bodyHeight := max(a.height-3-2*a.verticalMargin(), 6)
	if width >= 80 {
		leftW = clamp(width*44/100, 34, 68)
		rightW = max(width-leftW-1, 20)
		return leftW, rightW, bodyHeight, bodyHeight, false
	}
	leftH = max(bodyHeight/2, 4)
	rightH = max(bodyHeight-leftH, 4)
	return width, width, leftH, rightH, true
}

func (a *App) sizeTaskDetail() {
	leftW, rightW, leftH, rightH, _ := a.taskDetailGeometry()
	// Each pane has 2 border rows + 2 inner header rows (title + blank).
	a.taskDetail.leftVP.SetWidth(max(leftW-4, 10))
	a.taskDetail.leftVP.SetHeight(max(leftH-4, 1))
	a.taskDetail.rightVP.SetWidth(max(rightW-4, 10))
	a.taskDetail.rightVP.SetHeight(max(rightH-4, 1))
	a.taskDetail.chatInput.SetWidth(max(rightW-4, 10))
	if a.taskDetail.chatOpen {
		// The message box and its rule sit under the conversation.
		a.taskDetail.rightVP.SetHeight(max(rightH-4-chatInputRows-1, 1))
	}
}

func (a *App) refreshTaskDetailContent() {
	if !a.taskDetail.open {
		return
	}
	task := a.taskDetail.task
	leftW := max(a.taskDetail.leftVP.Width(), 10)
	a.taskDetail.leftVP.SetContent(taskDetailLeftContent(task, leftW, time.Now()))

	rightW := max(a.taskDetail.rightVP.Width(), 10)
	if a.taskDetail.chatOpen {
		follow := a.taskDetail.rightVP.AtBottom()
		a.taskDetail.rightVP.SetContent(a.chatContent(rightW))
		if follow {
			a.taskDetail.rightVP.GotoBottom()
		}
		return
	}
	follow := !a.taskDetail.logLoaded || a.taskDetail.rightVP.AtBottom()
	a.taskDetail.rightVP.SetContent(a.taskDetailRightContent(task, rightW))
	if follow && task.AgentRun != nil {
		a.taskDetail.rightVP.GotoBottom()
	}
}

func (a App) updateTaskDetailLog(msg taskDetailLogMsg) (tea.Model, tea.Cmd) {
	if !a.taskDetail.open || a.taskDetail.task.AgentRun == nil || msg.runID != a.taskDetail.task.AgentRun.ID {
		return a, nil
	}
	content := highlightLog(strings.TrimRight(msg.content, "\n"))
	if msg.err != nil {
		if os.IsNotExist(msg.err) {
			content = "The log is empty so far."
		} else {
			content = "Couldn't read the log: " + msg.err.Error()
		}
	}
	follow := !a.taskDetail.logLoaded || a.taskDetail.logRunID != msg.runID || a.taskDetail.rightVP.AtBottom()
	a.taskDetail.logRunID = msg.runID
	a.taskDetail.logLoaded = true
	a.taskDetail.logContent = strings.TrimRight(content, "\n")
	a.refreshTaskDetailContent()
	if follow && !a.taskDetail.chatOpen {
		a.taskDetail.rightVP.GotoBottom()
	}
	return a, nil
}

func (a App) updateTaskDetailTask(msg taskDetailTaskMsg) (tea.Model, tea.Cmd) {
	if !a.taskDetail.open {
		return a, nil
	}
	if msg.err != nil {
		if errors.Is(msg.err, sql.ErrNoRows) {
			a.closeTaskDetail()
		}
		return a, nil
	}
	prevRunID := int64(0)
	if a.taskDetail.task.AgentRun != nil {
		prevRunID = a.taskDetail.task.AgentRun.ID
	}
	a.taskDetail.task = msg.task
	if msg.task.AgentRun == nil {
		a.taskDetail.logRunID = 0
		a.taskDetail.logLoaded = false
		a.taskDetail.logContent = ""
	} else if msg.task.AgentRun.ID != prevRunID {
		a.taskDetail.logRunID = 0
		a.taskDetail.logLoaded = false
		a.taskDetail.logContent = ""
	}
	a.refreshTaskDetailContent()
	if msg.task.AgentRun != nil {
		return a, loadTaskDetailLog(*msg.task.AgentRun)
	}
	return a, nil
}

// syncTaskDetailFromSnapshot updates the open task details screen after a
// snapshot reload, falling back to a direct fetch when the task is no
// longer in the current list (for instance after it stops running on Home).
func (a *App) syncTaskDetailFromSnapshot() tea.Cmd {
	if !a.taskDetail.open {
		return nil
	}
	var found *model.Task
	for i := range a.active {
		if a.active[i].ID == a.taskDetail.taskID {
			t := a.active[i]
			found = &t
			break
		}
	}
	if found == nil {
		for i := range a.tasks {
			if a.tasks[i].ID == a.taskDetail.taskID {
				t := a.tasks[i]
				found = &t
				break
			}
		}
	}
	if found == nil {
		return tea.Batch(loadTaskDetailByID(a.taskDetail.taskID), loadChat(a.taskDetail.taskID))
	}
	chat := loadChat(a.taskDetail.taskID)
	prevRunID := int64(0)
	if a.taskDetail.task.AgentRun != nil {
		prevRunID = a.taskDetail.task.AgentRun.ID
	}
	a.taskDetail.task = *found
	if found.AgentRun == nil {
		a.taskDetail.logRunID = 0
		a.taskDetail.logLoaded = false
		a.taskDetail.logContent = ""
		a.refreshTaskDetailContent()
		return chat
	}
	if found.AgentRun.ID != prevRunID {
		a.taskDetail.logRunID = 0
		a.taskDetail.logLoaded = false
		a.taskDetail.logContent = ""
	}
	a.refreshTaskDetailContent()
	return tea.Batch(chat, loadTaskDetailLog(*found.AgentRun))
}

func (a App) updateTaskDetailKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	vp := &a.taskDetail.leftVP
	if a.taskDetail.focus == taskDetailRight {
		vp = &a.taskDetail.rightVP
	}
	switch {
	case msg.String() == "esc" || msg.String() == "backspace":
		a.closeTaskDetail()
		return a, loadSnapshot(a.currentFilter())
	case key.Matches(msg, a.keys.NextPane, a.keys.PrevPane) || msg.String() == "left" || msg.String() == "right":
		if a.taskDetail.focus == taskDetailLeft {
			a.taskDetail.focus = taskDetailRight
		} else {
			a.taskDetail.focus = taskDetailLeft
		}
		return a, nil
	case key.Matches(msg, a.keys.Top):
		vp.GotoTop()
		return a, nil
	case key.Matches(msg, a.keys.Bottom):
		vp.GotoBottom()
		return a, nil
	case key.Matches(msg, a.keys.Help):
		a.helpOpen = true
		return a, nil
	case key.Matches(msg, a.keys.Edit):
		a.screen = screenForm
		a.form.load(a.taskDetail.task, a.projects)
		a.form.setSize(a.formWidth(), a.height)
		return a, nil
	case key.Matches(msg, a.keys.Toggle, a.keys.Space):
		return a.toggleSelected()
	case key.Matches(msg, a.keys.Delete):
		return a.confirmDelete()
	case key.Matches(msg, a.keys.Priority):
		return a.cyclePriority()
	case key.Matches(msg, a.keys.Move):
		return a.openPicker()
	case key.Matches(msg, a.keys.Timer):
		return a.toggleTimer()
	case key.Matches(msg, a.keys.Report):
		return a.openReport()
	case key.Matches(msg, a.keys.Agent):
		return a.openAgentDialog()
	case key.Matches(msg, a.keys.AgentLog):
		return a.openLogViewer()
	case key.Matches(msg, a.keys.Files):
		return a.openFiles()
	case key.Matches(msg, a.keys.Undo):
		return a.undo()
	case msg.String() == "c":
		return a.openChat()
	case msg.String() == "C" && a.taskDetail.chatOpen:
		return a.closeChat()
	case msg.String() == "enter" && a.taskDetail.chatOpen:
		return a.openChat()
	case msg.String() == "ctrl+n" && a.taskDetail.chatOpen:
		return a.clearChatConversation()
	case msg.String() == "ctrl+x" && a.taskDetail.chatOpen:
		return a.stopChatReply()
	}
	var cmd tea.Cmd
	*vp, cmd = vp.Update(msg)
	return a, cmd
}

func (a App) updateTaskDetailMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	m := msg.Mouse()
	headerY := a.verticalMargin()
	marginX := a.horizontalMargin()
	leftW, _, leftH, _, stacked := a.taskDetailGeometry()

	inRight := func() bool {
		if stacked {
			return m.Y >= headerY+1+leftH
		}
		return m.X >= marginX+leftW+1
	}

	switch msg.(type) {
	case tea.MouseClickMsg:
		if m.Button != tea.MouseLeft {
			return a, nil
		}
		// Clicking "← Back" in the header closes the screen.
		if m.Y == headerY && m.X >= marginX && m.X < marginX+24 {
			a.closeTaskDetail()
			return a, loadSnapshot(a.currentFilter())
		}
		if m.Y > headerY {
			if inRight() {
				a.taskDetail.focus = taskDetailRight
			} else {
				a.taskDetail.focus = taskDetailLeft
			}
		}
	case tea.MouseWheelMsg:
		if m.Y <= headerY {
			return a, nil
		}
		vp := &a.taskDetail.leftVP
		if inRight() {
			vp = &a.taskDetail.rightVP
		}
		if m.Button == tea.MouseWheelUp {
			vp.ScrollUp(3)
		} else if m.Button == tea.MouseWheelDown {
			vp.ScrollDown(3)
		}
	}
	return a, nil
}

func (a App) taskDetailScreen() string {
	width := a.contentWidth()
	task := a.taskDetail.task
	now := time.Now()

	backLabel := mutedStyle.Render("← Back")
	if a.kanban.open {
		backLabel = mutedStyle.Render("← Back to Kanban")
	}
	rightHeader := mutedStyle.Render(task.ProjectName)
	if running := task.Running(); running != nil {
		rightHeader = timerStyle().Render("▶ " + formatClock(task.TrackedTime(now)))
	}
	prefix := badgeStyle.Render(AppName) + "  " + backLabel + "  "
	titleBudget := max(width-lipgloss.Width(prefix)-lipgloss.Width(rightHeader)-2, 8)
	title := brightStyle.Render(titleLine(task.Title, titleBudget))
	headerLeft := prefix + title
	gap := max(width-lipgloss.Width(headerLeft)-lipgloss.Width(rightHeader), 1)
	header := padRight(headerLeft+strings.Repeat(" ", gap)+rightHeader, width)

	leftW, rightW, leftH, rightH, stacked := a.taskDetailGeometry()
	leftPane := a.taskDetailLeftPane(leftW, leftH)
	rightPane := a.taskDetailRightPane(rightW, rightH)

	var body string
	if stacked {
		body = lipgloss.JoinVertical(lipgloss.Left, leftPane, rightPane)
	} else {
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, paneSpacer(leftH), rightPane)
	}

	hints := hint(
		[2]string{"tab", "switch column"},
		[2]string{"↑/↓", "scroll"},
		[2]string{"g/G", "top/bottom"},
		[2]string{"e", "edit"},
		[2]string{"s", "timer"},
		[2]string{"A", "agent"},
		[2]string{"c", "talk"},
		[2]string{"x", "done"},
		[2]string{"f", "files"},
		[2]string{"esc", "back"},
	)
	if a.taskDetail.typing {
		hints = hint(
			[2]string{"enter", "send"},
			[2]string{"alt+enter", "new line"},
			[2]string{"pgup/pgdn", "scroll"},
			[2]string{"ctrl+x", "stop reply"},
			[2]string{"esc", "stop typing"},
		)
	}
	hints = padRight(lipgloss.NewStyle().MaxWidth(width).Render(hints), width)
	return a.frame(strings.Join([]string{header, body, a.statusView(), hints}, "\n"))
}

func (a App) taskDetailLeftPane(width, height int) string {
	innerWidth := max(width-4, 8)
	innerHeight := max(height-2, 2)
	title := headingStyle.Render("TASK DETAILS")
	status := lipgloss.NewStyle().Foreground(c(statusForeground(a.taskDetail.task.Status))).Render("● " + statusLabel(a.taskDetail.task.Status))
	head := padRight(title, max(innerWidth-lipgloss.Width(status), 1)) + status
	head = lipgloss.NewStyle().MaxWidth(innerWidth).Render(head)

	lines := strings.Split(a.taskDetail.leftVP.View(), "\n")
	visible := max(innerHeight-2, 1)
	if len(lines) > visible {
		lines = lines[:visible]
	}
	for len(lines) < visible {
		lines = append(lines, "")
	}
	return pane(width, height, a.taskDetail.focus == taskDetailLeft).Render(head + "\n\n" + strings.Join(lines, "\n"))
}

func (a App) taskDetailRightPane(width, height int) string {
	innerWidth := max(width-4, 8)
	innerHeight := max(height-2, 2)
	task := a.taskDetail.task
	if a.taskDetail.chatOpen {
		heading, badge := a.chatHeading()
		head := padRight(heading, max(innerWidth-lipgloss.Width(badge), 1)) + badge
		head = lipgloss.NewStyle().MaxWidth(innerWidth).Render(head)
		lines := strings.Split(a.taskDetail.rightVP.View(), "\n")
		visible := max(innerHeight-2-chatInputRows-1, 1)
		if len(lines) > visible {
			lines = lines[:visible]
		}
		for len(lines) < visible {
			lines = append(lines, "")
		}
		body := strings.Join(lines, "\n") + "\n" + a.chatInputView(innerWidth)
		return pane(width, height, a.taskDetail.focus == taskDetailRight).Render(head + "\n\n" + body)
	}

	heading := headingStyle.Render("AGENT STREAM")
	badge := mutedStyle.Render("idle")
	switch {
	case task.AgentRun != nil:
		run := task.AgentRun
		heading = brightStyle.Render(strings.ToUpper(agent.Name(run.Agent)))
		switch run.Status {
		case model.AgentStarting, model.AgentRunning:
			badge = lipgloss.NewStyle().Foreground(c(colorPalette.Info)).Bold(true).Render("● LIVE · " + agentStatusText(run.Status))
			if task.Question != nil {
				badge = lipgloss.NewStyle().Foreground(c(colorPalette.Medium)).Bold(true).Render("? NEEDS YOU · A to answer")
			}
		case model.AgentNeedsReview:
			badge = lipgloss.NewStyle().Foreground(c(colorPalette.Low)).Bold(true).Render("✓ " + agentStatusText(run.Status))
		case model.AgentFailed:
			badge = errorStyle.Render("✗ " + agentStatusText(run.Status))
		default:
			badge = mutedStyle.Render("■ " + agentStatusText(run.Status))
		}
	case task.PendingAgent != "" && task.Status != model.StatusDone:
		heading = brightStyle.Render(strings.ToUpper(agent.Name(task.PendingAgent)))
		badge = lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Bold(true).Render("◇ queued")
	}

	head := padRight(heading, max(innerWidth-lipgloss.Width(badge), 1)) + badge
	head = lipgloss.NewStyle().MaxWidth(innerWidth).Render(head)

	lines := strings.Split(a.taskDetail.rightVP.View(), "\n")
	visible := max(innerHeight-2, 1)
	if len(lines) > visible {
		lines = lines[:visible]
	}
	for len(lines) < visible {
		lines = append(lines, "")
	}
	return pane(width, height, a.taskDetail.focus == taskDetailRight).Render(head + "\n\n" + strings.Join(lines, "\n"))
}

// taskDetailLeftContent renders all task details for the left column of the
// task details screen.
func taskDetailLeftContent(task model.Task, width int, now time.Time) string {
	created := task.CreatedAt.Local()
	createdText := created.Format("Jan 2")
	if created.Year() != time.Now().Year() {
		createdText = created.Format("Jan 2, 2006")
	}
	title := brightStyle.Render(wrapText(task.Title, width))
	if task.Status == model.StatusDone {
		title = doneStyle.Render(wrapText(task.Title, width))
	}
	rows := []string{
		title,
		"",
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
	if name := runningAgentName(task); name != "" {
		rows = append(rows, keyValue("Agent", name, width, colorPalette.Info))
	} else if task.AgentRun != nil {
		rows = append(rows, keyValue("Agent", agent.Name(task.AgentRun.Agent)+" ("+agentStatusText(task.AgentRun.Status)+")", width, colorPalette.Muted))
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
		subTitle := titleLine(sub.Title, max(width-4, 4))
		if sub.Done {
			subs = append(subs, doneCheckStyle.Render("[x]")+" "+doneStyle.Render(subTitle))
		} else {
			subs = append(subs, textStyle.Render("[ ]")+" "+textStyle.Render(subTitle))
		}
	}
	if len(task.Subtasks) == 0 {
		subs = append(subs, mutedStyle.Render("None"))
	}

	content := append(rows, "", divider, "", timeSection(task, width, now), "", headingStyle.Render("NOTES"), noteBody, "", strings.Join(subs, "\n"), "", attachmentSection(task, width))
	return lipgloss.JoinVertical(lipgloss.Left, content...)
}

// taskDetailRightContent builds the live agent output view for the right
// column of the task details screen.
func (a App) taskDetailRightContent(task model.Task, width int) string {
	run := task.AgentRun
	if run == nil {
		if task.PendingAgent != "" && task.Status != model.StatusDone {
			return strings.Join([]string{
				lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Bold(true).Render("◇ " + agent.Name(task.PendingAgent) + " is queued"),
				"",
				mutedStyle.Render(wrapText("It will start automatically when you start this task.", width)),
				"",
				keyStyle.Render("s") + mutedStyle.Render(" start task") + mutedStyle.Render("  ·  ") + keyStyle.Render("A") + mutedStyle.Render(" change or unassign"),
			}, "\n")
		}
		msg := "Assign an AI coding agent to watch its realtime stream here."
		if a.projectSource(task.ProjectID) == "" {
			msg = "Set this project's source folder in its agent settings to let an AI agent work on this task."
		}
		lines := []string{
			brightStyle.Render("No agent output yet"),
			"",
			mutedStyle.Render(wrapText(msg, width)),
		}
		if task.Status != model.StatusDone {
			lines = append(lines, "", keyStyle.Render("A")+mutedStyle.Render(" assign agent")+mutedStyle.Render("  ·  ")+keyStyle.Render("c")+mutedStyle.Render(" talk it through first"))
		}
		return strings.Join(lines, "\n")
	}

	var parts []string
	if run.Workdir != "" {
		parts = append(parts, mutedStyle.Render("Working in "+truncate(shortenHome(run.Workdir), max(width-11, 8))))
	}
	if run.Error != "" && run.Status != model.AgentCancelled {
		parts = append(parts, "", errorStyle.Render(wrapText("✗ "+run.Error, width)))
	}
	if summary := strings.TrimSpace(run.Summary); summary != "" {
		parts = append(parts, "", headingStyle.Render("RUN SUMMARY"), textStyle.Render(wrapText(summary, width)))
	}
	if len(parts) > 0 {
		parts = append(parts, faintStyle.Render(strings.Repeat("╌", max(width, 4))))
	}
	if !a.taskDetail.logLoaded {
		parts = append(parts, mutedStyle.Render("Loading agent stream…"))
	} else if a.taskDetail.logContent == "" {
		parts = append(parts, mutedStyle.Render("The log is empty so far."))
	} else {
		parts = append(parts, a.taskDetail.logContent)
	}
	return strings.Join(parts, "\n")
}
