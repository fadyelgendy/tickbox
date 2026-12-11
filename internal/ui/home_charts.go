package ui

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// homeMaxWidth is the widest Home's content gets; on wider terminals it
// stays centered rather than stretching.
const homeMaxWidth = 120

// chartBarRows is the height of the column charts, in rows.
const chartBarRows = 4

// chartBoxLines is the inner height of every chart box: a title, the bars
// and an axis line.
const chartBoxLines = chartBarRows + 2

// chartsView lays out Home's charts in boxes, in rows of lines, the most
// useful first: tasks done and time tracked over the last two weeks, then
// the open tasks by project and by priority. Narrow widths get one box per
// row and leave out the time tracked and the priorities.
func (a App) chartsView(width int) [][]string {
	done := make([]float64, len(a.charts.Days))
	tracked := make([]float64, len(a.charts.Days))
	totalDone, totalTracked := 0, int64(0)
	for i, d := range a.charts.Days {
		done[i] = float64(d.Done)
		tracked[i] = float64(d.Tracked)
		totalDone += d.Done
		totalTracked += d.Tracked
	}
	days := len(a.charts.Days)
	doneBox := func(w int) string {
		return chartBox(w, chartTitle(fmt.Sprintf("DONE · %d DAYS", days), fmt.Sprintf("%d tasks", totalDone), w-4),
			a.columnChart(done, w-4, colorPalette.Low))
	}
	trackedBox := func(w int) string {
		return chartBox(w, chartTitle(fmt.Sprintf("TRACKED · %d DAYS", days), formatDuration(time.Duration(totalTracked)*time.Second), w-4),
			a.columnChart(tracked, w-4, colorPalette.Accent))
	}
	projectsBox := func(w int) string {
		return chartBox(w, chartTitle("OPEN BY PROJECT", fmt.Sprint(a.stats.Open), w-4), a.projectBars(w-4))
	}
	priorityBox := func(w int) string {
		return chartBox(w, chartTitle("OPEN BY PRIORITY", fmt.Sprint(a.stats.Open), w-4), a.priorityBars(w-4))
	}

	if width < 76 {
		return [][]string{strings.Split(doneBox(width), "\n"), strings.Split(projectsBox(width), "\n")}
	}
	// Both columns get the same width, an odd column going to the gap.
	left := (width - 1) / 2
	right := left
	gap := strings.Repeat(" ", width-left-right)
	row := func(l, r string) []string {
		return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, l, gap, r), "\n")
	}
	return [][]string{row(doneBox(left), trackedBox(right)), row(projectsBox(left), priorityBox(right))}
}

// chartBox draws a chart in a box of the given width, the inner lines
// padded to chartBoxLines.
func chartBox(width int, title string, body []string) string {
	lines := append([]string{title}, body...)
	lines = fitLines(lines, max(width-4, 1), chartBoxLines)
	return paneStyle.Width(width).Render(strings.Join(lines, "\n"))
}

// chartTitle is a chart's heading, with its total on the right.
func chartTitle(title, total string, width int) string {
	right := mutedStyle.Render(total)
	return padRight(headingStyle.Render(title), max(width-lipgloss.Width(right), 0)) + right
}

// columnChart draws one column per day, chartBarRows high, scaled to the
// busiest day, over an axis line naming the first day and today. Days
// without any show as a faint baseline.
func (a App) columnChart(values []float64, width int, color string) []string {
	n := len(values)
	if n == 0 || width < n {
		return []string{mutedStyle.Render("Too narrow for this chart")}
	}
	slot := width / n
	barWidth := max(slot-1, 1)
	if slot >= 4 {
		barWidth = slot - 2
	}
	gap := slot - barWidth
	peak := 0.0
	for _, v := range values {
		peak = math.Max(peak, v)
	}
	levels := []rune(" ▁▂▃▄▅▆▇█")
	bar := lipgloss.NewStyle().Foreground(c(color))
	lines := make([]string, chartBarRows)
	for row := range lines {
		level := chartBarRows - 1 - row
		var b strings.Builder
		for i, v := range values {
			if i > 0 {
				b.WriteString(strings.Repeat(" ", gap))
			}
			units := 0
			if peak > 0 && v > 0 {
				units = max(int(math.Ceil(v/peak*chartBarRows*8)), 1)
			}
			cell := clamp(units-level*8, 0, 8)
			switch {
			case cell > 0:
				b.WriteString(bar.Render(strings.Repeat(string(levels[cell]), barWidth)))
			case level == 0:
				b.WriteString(faintStyle.Render(strings.Repeat("▁", barWidth)))
			default:
				b.WriteString(strings.Repeat(" ", barWidth))
			}
		}
		lines[row] = b.String()
	}
	used := slot*n - gap
	first, last := "", "today"
	if len(a.charts.Days) > 0 {
		first = a.charts.Days[0].Date.Format("2 Jan")
	}
	axis := padRight(first, max(used-lipgloss.Width(last), 0)) + last
	lines = append(lines, mutedStyle.Render(truncate(axis, width)))
	// The columns sit in the middle of the room they leave.
	if indent := strings.Repeat(" ", (width-used)/2); indent != "" {
		for i := range lines {
			lines[i] = indent + lines[i]
		}
	}
	return lines
}

// barRow is one labelled horizontal bar.
type barRow struct {
	label string
	value int
	color string
}

// horizontalBars draws labelled bars scaled to the largest value, each
// with its count on the right.
func horizontalBars(rows []barRow, width int) []string {
	labelWidth := 0
	peak := 0
	for _, r := range rows {
		labelWidth = max(labelWidth, lipgloss.Width(r.label))
		peak = max(peak, r.value)
	}
	labelWidth = min(labelWidth, max(width/3, 6))
	countWidth := len(fmt.Sprint(peak))
	barWidth := max(width-labelWidth-countWidth-2, 1)
	partial := []rune(" ▏▎▍▌▋▊▉")
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		eighths := 0
		if peak > 0 && r.value > 0 {
			eighths = max(r.value*barWidth*8/peak, 1)
		}
		bar := strings.Repeat("█", eighths/8)
		if rest := eighths % 8; rest > 0 {
			bar += string(partial[rest])
		}
		painted := lipgloss.NewStyle().Foreground(c(r.color)).Render(bar)
		if eighths == 0 {
			painted = faintStyle.Render("·")
		}
		lines = append(lines, textStyle.Render(padRight(truncate(r.label, labelWidth), labelWidth))+" "+
			padRight(painted, barWidth)+" "+mutedStyle.Render(padLeft(fmt.Sprint(r.value), countWidth)))
	}
	return lines
}

// projectBars are the projects with the most open tasks; the rest are
// summed on a last line when they don't all fit.
func (a App) projectBars(width int) []string {
	projects := make([]model.Project, 0, len(a.projects))
	for _, p := range a.projects {
		if p.OpenCount > 0 {
			projects = append(projects, p)
		}
	}
	if len(projects) == 0 {
		return []string{mutedStyle.Render("No open tasks")}
	}
	sort.SliceStable(projects, func(i, j int) bool { return projects[i].OpenCount > projects[j].OpenCount })
	room := chartBoxLines - 1
	rows := make([]barRow, 0, room)
	for i, p := range projects {
		if i == room-1 && len(projects) > room {
			rest := 0
			for _, q := range projects[i:] {
				rest += q.OpenCount
			}
			rows = append(rows, barRow{fmt.Sprintf("%d more", len(projects)-i), rest, colorPalette.Muted})
			break
		}
		rows = append(rows, barRow{p.Name, p.OpenCount, colorPalette.Info})
	}
	return horizontalBars(rows, width)
}

// priorityBars are the open tasks of each priority, high first.
func (a App) priorityBars(width int) []string {
	open := a.charts.OpenByPriority
	rows := []barRow{
		{"High", open[model.PriorityHigh], priorityForeground(int(model.PriorityHigh))},
		{"Medium", open[model.PriorityMedium], priorityForeground(int(model.PriorityMedium))},
		{"Low", open[model.PriorityLow], priorityForeground(int(model.PriorityLow))},
		{"None", open[model.PriorityNone], colorPalette.Muted},
	}
	return horizontalBars(rows, width)
}
