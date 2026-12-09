package ui

import (
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

// logTailBytes is how much of the end of a log the viewer reads.
const logTailBytes = 512 * 1024

// logViewer shows an agent run's log full screen, following new output
// while the agent works.
type logViewer struct {
	open     bool
	run      model.AgentRun
	title    string
	viewport viewport.Model
	loaded   bool
}

type logLoadedMsg struct {
	runID   int64
	content string
	err     error
}

func (a App) openLogViewer() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	if task.AgentRun == nil {
		a.errorText = "No agent has worked on this task yet"
		return a, nil
	}
	vp := viewport.New()
	vp.SoftWrap = true
	a.logView = logViewer{open: true, run: *task.AgentRun, title: task.Title, viewport: vp}
	a.sizeLogViewer()
	a.errorText = ""
	return a, loadLog(a.logView.run)
}

func (a *App) sizeLogViewer() {
	width := a.contentWidth()
	a.logView.viewport.SetWidth(max(width-4, 10))
	a.logView.viewport.SetHeight(max(a.height-3-2*a.verticalMargin()-2, 3))
}

func loadLog(run model.AgentRun) tea.Cmd {
	return func() tea.Msg {
		content, err := readTail(run.LogPath, logTailBytes)
		return logLoadedMsg{runID: run.ID, content: content, err: err}
	}
}

// readTail returns up to limit bytes from the end of a file, starting at a
// line boundary when it had to cut.
func readTail(path string, limit int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	start := info.Size() - limit
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return "", err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	text := string(data)
	if start > 0 {
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = "…\n" + text[i+1:]
		}
	}
	return text, nil
}

func (a App) updateLogLoaded(msg logLoadedMsg) (tea.Model, tea.Cmd) {
	if !a.logView.open || msg.runID != a.logView.run.ID {
		return a, nil
	}
	content := msg.content
	if msg.err != nil {
		if os.IsNotExist(msg.err) {
			content = "The log is empty so far."
		} else {
			content = "Couldn't read the log: " + msg.err.Error()
		}
	}
	vp := &a.logView.viewport
	follow := !a.logView.loaded || vp.AtBottom()
	vp.SetContent(strings.TrimRight(content, "\n"))
	if follow {
		vp.GotoBottom()
	}
	a.logView.loaded = true
	// Keep the run's status current for the header.
	for _, task := range a.tasks {
		if task.AgentRun != nil && task.AgentRun.ID == a.logView.run.ID {
			a.logView.run = *task.AgentRun
		}
	}
	return a, nil
}

func (a App) updateLogViewer(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "L":
		a.logView = logViewer{}
		return a, nil
	case "g", "home":
		a.logView.viewport.GotoTop()
		return a, nil
	case "G", "end":
		a.logView.viewport.GotoBottom()
		return a, nil
	}
	var cmd tea.Cmd
	a.logView.viewport, cmd = a.logView.viewport.Update(msg)
	return a, cmd
}

func (a App) logScreen() string {
	width := a.contentWidth()
	run := a.logView.run
	status := agentStatusText(run.Status)
	title := truncate("“"+titleLine(a.logView.title, width)+"”", max(width-40, 10))
	header := padRight(badgeStyle.Render("TICKBOX")+"  "+brightStyle.Render(agent.Name(run.Agent)+" log")+"  "+mutedStyle.Render(title+" · "+status), width)
	bodyHeight := max(a.height-3-2*a.verticalMargin(), 6)
	body := pane(width, bodyHeight, true).Render(a.logView.viewport.View())
	hints := hint(
		[2]string{"↑/↓", "scroll"},
		[2]string{"g/G", "top/bottom"},
		[2]string{"L/esc", "close"},
		[2]string{"q", "quit"},
	)
	hints = padRight(lipgloss.NewStyle().MaxWidth(width).Render(hints), width)
	return a.frame(strings.Join([]string{header, body, a.statusView(), hints}, "\n"))
}

// agentStatusText describes a run's status in a few words.
func agentStatusText(status model.AgentStatus) string {
	return map[model.AgentStatus]string{
		model.AgentStarting:    "starting",
		model.AgentRunning:     "working",
		model.AgentNeedsReview: "ready for review",
		model.AgentFailed:      "failed",
		model.AgentCancelled:   "stopped",
	}[status]
}
