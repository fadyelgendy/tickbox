package ui

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

type reportPeriod int

const (
	periodToday reportPeriod = iota
	periodWeek
	periodAll
	periodCount
)

func (p reportPeriod) label() string {
	switch p {
	case periodToday:
		return "Today"
	case periodWeek:
		return "This week"
	default:
		return "All time"
	}
}

// since is the start of the period in local time; zero means all time.
// Weeks start on Monday.
func (p reportPeriod) since(now time.Time) time.Time {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch p {
	case periodToday:
		return midnight
	case periodWeek:
		back := (int(midnight.Weekday()) + 6) % 7
		return midnight.AddDate(0, 0, -back)
	default:
		return time.Time{}
	}
}

type reportState struct {
	open     bool
	period   reportPeriod
	rows     []store.TimeReportRow
	selected int
}

type reportMsg struct {
	period reportPeriod
	rows   []store.TimeReportRow
}

func loadReport(period reportPeriod) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		rows, err := currentStore.TimeReport(ctx, period.since(time.Now()))
		if err != nil {
			return errorMsg{err}
		}
		return reportMsg{period: period, rows: rows}
	}
}

// sortedReportRows orders rows by total time, longest first, measured now
// so a running timer moves its task up as it grows.
func sortedReportRows(rows []store.TimeReportRow, now time.Time) []store.TimeReportRow {
	out := append([]store.TimeReportRow(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := out[i].Total(now), out[j].Total(now)
		if ti != tj {
			return ti > tj
		}
		return out[i].TaskID < out[j].TaskID
	})
	return out
}

func (a App) openReport() (tea.Model, tea.Cmd) {
	a.report.open = true
	a.report.selected = 0
	return a, loadReport(a.report.period)
}

func (a App) updateReport(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, a.keys.Report, a.keys.Clear):
		a.report.open = false
		return a, nil
	case key.Matches(msg, a.keys.CycleLeft, a.keys.PrevPane):
		a.report.period = (a.report.period + periodCount - 1) % periodCount
		a.report.selected = 0
		return a, loadReport(a.report.period)
	case key.Matches(msg, a.keys.CycleRight, a.keys.NextPane):
		a.report.period = (a.report.period + 1) % periodCount
		a.report.selected = 0
		return a, loadReport(a.report.period)
	case key.Matches(msg, a.keys.Up):
		a.report.selected = max(a.report.selected-1, 0)
	case key.Matches(msg, a.keys.Down):
		a.report.selected = clamp(a.report.selected+1, 0, max(len(a.report.rows)-1, 0))
	case key.Matches(msg, a.keys.Top):
		a.report.selected = 0
	case key.Matches(msg, a.keys.Bottom):
		a.report.selected = max(len(a.report.rows)-1, 0)
	}
	return a, nil
}

func (a App) reportScreen() string {
	width := a.contentWidth()
	tabs := make([]string, periodCount)
	for p := reportPeriod(0); p < periodCount; p++ {
		if p == a.report.period {
			tabs[p] = tabActiveStyle.Render(p.label())
		} else {
			tabs[p] = tabStyle.Render(p.label())
		}
	}
	header := padRight(badgeStyle.Render("TICKBOX")+"  "+brightStyle.Render("Time report")+"   "+strings.Join(tabs, "  "), width)
	bodyHeight := max(a.height-3-2*a.verticalMargin(), 6)
	body := a.reportBody(width, bodyHeight, time.Now())
	hints := hint(
		[2]string{"←/→", "period"},
		[2]string{"↑/↓", "scroll"},
		[2]string{"t/esc", "close"},
		[2]string{"q", "quit"},
	)
	hints = padRight(lipgloss.NewStyle().MaxWidth(width).Render(hints), width)
	return a.frame(strings.Join([]string{header, body, a.statusView(), hints}, "\n"))
}

func (a App) reportBody(width, height int, now time.Time) string {
	innerWidth, innerHeight := width-4, height-2
	rows := sortedReportRows(a.report.rows, now)

	const (
		sessionsWidth = 8
		totalWidth    = 8
	)
	projectWidth := clamp(innerWidth/6, 8, 18)
	barWidth := clamp(innerWidth/6, 0, 20)
	if innerWidth < 70 {
		barWidth = 0
	}
	if innerWidth < 50 {
		projectWidth = 0
	}
	fixed := 3 + sessionsWidth + totalWidth + 2
	if projectWidth > 0 {
		fixed += projectWidth + 2
	}
	if barWidth > 0 {
		fixed += barWidth + 2
	}
	titleWidth := max(innerWidth-fixed, 8)

	line := func(cursor, title, project, bar, sessions, total string) string {
		row := cursor + padRight(title, titleWidth)
		if projectWidth > 0 {
			row += "  " + padRight(project, projectWidth)
		}
		if barWidth > 0 {
			row += "  " + padRight(bar, barWidth)
		}
		row += padLeft(sessions, sessionsWidth) + "  " + padLeft(total, totalWidth)
		return padRight(row, innerWidth)
	}

	var grand time.Duration
	var longest time.Duration
	for _, r := range rows {
		total := r.Total(now)
		grand += total
		longest = max64(longest, total)
	}

	lines := []string{headingStyle.Render(line("   ", "TASK", "PROJECT", "", "SESSIONS", "TOTAL"))}
	var body []string
	for i, r := range rows {
		total := r.Total(now)
		selected := i == a.report.selected
		cursor := "   "
		if selected {
			cursor = " " + cursorStyle.Render("›") + " "
		}
		titleStyle := textStyle
		switch {
		case selected:
			titleStyle = brightStyle
		case r.Status == model.StatusDone:
			titleStyle = doneStyle
		}
		title := titleStyle.Render(truncate(titleLine(r.Title, titleWidth), titleWidth))
		totalText := textStyle.Render(formatDuration(total))
		if r.RunningSince != nil {
			// The running task shows a live clock and a marker.
			title = timerStyle().Render("▶ ") + titleStyle.Render(truncate(titleLine(r.Title, titleWidth-2), titleWidth-2))
			totalText = timerStyle().Render(formatDuration(total))
		}
		bar := ""
		if barWidth > 0 && longest > 0 {
			filled := max(int(int64(barWidth)*int64(total)/int64(longest)), 1)
			bar = progressStyle.Render(strings.Repeat("━", filled)) + faintStyle.Render(strings.Repeat("━", barWidth-filled))
		}
		row := line(cursor, title, mutedStyle.Render(truncate(r.Project, projectWidth)), bar,
			mutedStyle.Render(fmt.Sprintf("%d", r.Sessions)), totalText)
		if selected {
			row = paint(row, colorPalette.Selected)
		}
		body = append(body, row)
	}
	if len(rows) == 0 {
		body = append(body,
			"",
			mutedStyle.Render("   No time logged "+strings.ToLower(periodPhrase(a.report.period))+"."),
			mutedStyle.Render("   Select a task and press ")+keyStyle.Render("s")+mutedStyle.Render(" to start a timer."),
		)
	}

	footer := []string{
		faintStyle.Render(strings.Repeat("╌", max(innerWidth, 4))),
		line("   ", brightStyle.Render(fmt.Sprintf("%d %s", len(rows), plural(len(rows), "task", "tasks"))), "", "", "", brightStyle.Render(formatDuration(grand))),
	}

	visible := max(innerHeight-len(lines)-len(footer), 1)
	offset := clamp(a.report.selected-visible+1, 0, max(len(body)-visible, 0))
	end := min(offset+visible, len(body))
	lines = append(lines, body[offset:end]...)
	for len(lines) < innerHeight-len(footer) {
		lines = append(lines, "")
	}
	lines = append(lines, footer...)
	return pane(width, height, true).Render(strings.Join(lines, "\n"))
}

func periodPhrase(p reportPeriod) string {
	switch p {
	case periodToday:
		return "today"
	case periodWeek:
		return "this week"
	default:
		return "yet"
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func max64(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}
