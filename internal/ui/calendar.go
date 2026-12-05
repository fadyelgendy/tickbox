package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/dateparse"
)

type calendarField int

const (
	calendarDays calendarField = iota
	calendarHour
	calendarMinute
)

// calendar is the date/time popup opened with enter on the Due field.
type calendar struct {
	open   bool
	day    time.Time // selected date, at local midnight
	hour   int
	minute int
	field  calendarField
}

const minuteStep = 5

// openCalendar starts on the currently typed due date, or today at 09:00.
func (a *App) openCalendar() {
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, now.Location())
	if parsed, err := dateparse.Parse(now, a.form.due.Value()); err == nil && parsed != nil {
		start = parsed.Local()
	}
	a.calendar = calendar{
		open:   true,
		day:    time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, start.Location()),
		hour:   start.Hour(),
		minute: start.Minute(),
	}
}

func (c calendar) value() time.Time {
	return time.Date(c.day.Year(), c.day.Month(), c.day.Day(), c.hour, c.minute, 0, 0, c.day.Location())
}

// addMonths moves by whole months, clamping the day so Jan 31 + 1 month
// lands on the last day of February instead of rolling into March.
func addMonths(day time.Time, months int) time.Time {
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, day.Location()).AddDate(0, months, 0)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(day.Day(), last), 0, 0, 0, 0, day.Location())
}

func (a App) updateCalendar(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := &a.calendar
	switch msg.String() {
	case "esc":
		c.open = false
		return a, nil
	case "enter":
		a.form.due.SetValue(dateparse.FormatShort(time.Now(), c.value()))
		a.form.due.CursorEnd()
		a.form.dueError = ""
		c.open = false
		return a, nil
	case "backspace", "delete":
		a.form.due.SetValue("")
		a.form.dueError = ""
		c.open = false
		return a, nil
	case "tab":
		c.field = (c.field + 1) % 3
		return a, nil
	case "shift+tab":
		c.field = (c.field + 2) % 3
		return a, nil
	case "[", "pgup":
		c.day = addMonths(c.day, -1)
		return a, nil
	case "]", "pgdown":
		c.day = addMonths(c.day, 1)
		return a, nil
	case "t":
		now := time.Now()
		c.day = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		return a, nil
	}

	up := msg.String() == "up" || msg.String() == "k"
	down := msg.String() == "down" || msg.String() == "j"
	left := msg.String() == "left" || msg.String() == "h"
	right := msg.String() == "right" || msg.String() == "l"
	switch c.field {
	case calendarDays:
		switch {
		case left:
			c.day = c.day.AddDate(0, 0, -1)
		case right:
			c.day = c.day.AddDate(0, 0, 1)
		case up:
			c.day = c.day.AddDate(0, 0, -7)
		case down:
			c.day = c.day.AddDate(0, 0, 7)
		}
	case calendarHour, calendarMinute:
		switch {
		case left:
			c.field = calendarHour
		case right:
			c.field = calendarMinute
		case up && c.field == calendarHour:
			c.hour = (c.hour + 1) % 24
		case down && c.field == calendarHour:
			c.hour = (c.hour + 23) % 24
		case up:
			c.minute = (c.minute/minuteStep*minuteStep + minuteStep) % 60
		case down:
			c.minute = ((c.minute+minuteStep-1)/minuteStep*minuteStep - minuteStep + 60) % 60
		}
	}
	return a, nil
}

func (a App) calendarView() string {
	cal := a.calendar
	const inner = 27 // 7 day columns of 3 cells, plus room for the arrows
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	heading := brightStyle.Render("Due date")
	cancel := mutedStyle.Render("esc back")
	header := heading + strings.Repeat(" ", max(inner-lipgloss.Width(heading)-lipgloss.Width(cancel), 1)) + cancel

	title := cal.day.Format("January 2006")
	monthRow := mutedStyle.Render("‹") + strings.Repeat(" ", max((inner-2-len(title))/2, 1)) + textStyle.Bold(true).Render(title)
	monthRow = padRight(monthRow, inner-1) + mutedStyle.Render("›")

	weekdays := []string{}
	for i, name := range []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"} {
		style := mutedStyle
		if i >= 5 {
			style = faintStyle
		}
		weekdays = append(weekdays, style.Render(name))
	}
	weekRow := " " + strings.Join(weekdays, " ")

	// Six week rows keep the popup the same height for every month.
	first := time.Date(cal.day.Year(), cal.day.Month(), 1, 0, 0, 0, 0, cal.day.Location())
	cell := first.AddDate(0, 0, -((int(first.Weekday()) + 6) % 7))
	grid := make([]string, 0, 6)
	for week := 0; week < 6; week++ {
		var row strings.Builder
		for weekday := 0; weekday < 7; weekday++ {
			label := fmt.Sprintf("%2d", cell.Day())
			style := textStyle
			switch {
			case cell.Month() != cal.day.Month():
				style = faintStyle
			case cell.Before(today):
				style = mutedStyle
			case weekday >= 5:
				style = mutedStyle
			}
			if cell.Equal(today) {
				style = style.Foreground(c(colorPalette.Low)).Underline(true)
			}
			text := " " + style.Render(label)
			if cell.Equal(cal.day) {
				if cal.field == calendarDays {
					text = paint(" "+lipgloss.NewStyle().Foreground(c(colorPalette.Background)).Bold(true).Render(label), colorPalette.Accent)
				} else {
					text = " " + accentStyle.Bold(true).Underline(true).Render(label)
				}
			}
			row.WriteString(text)
			cell = cell.AddDate(0, 0, 1)
		}
		grid = append(grid, row.String())
	}

	segment := func(value int, focused bool) string {
		text := fmt.Sprintf("%02d", value)
		if focused {
			return paint(" "+brightStyle.Render(text)+" ", colorPalette.Selected)
		}
		return " " + textStyle.Render(text) + " "
	}
	timeRow := mutedStyle.Render("Time  ") + segment(cal.hour, cal.field == calendarHour) +
		mutedStyle.Render(":") + segment(cal.minute, cal.field == calendarMinute)

	value := cal.value()
	preview := brightStyle.Render(value.Format("Mon, Jan 2"))
	if value.Year() != now.Year() {
		preview = brightStyle.Render(value.Format("Mon, Jan 2 2006"))
	}
	preview += mutedStyle.Render(" · ") + brightStyle.Render(value.Format("15:04"))

	lines := []string{header, "", monthRow, weekRow}
	lines = append(lines, grid...)
	lines = append(lines, "", timeRow, "", preview)
	padY := 1
	if a.height < 26 {
		padY = 0
	}
	body := lipgloss.NewStyle().Padding(padY, 2).Width(inner + 6).Render(a.fixedWidth(strings.Join(lines, "\n"), inner))
	return paint(formModalStyle.Render(body), colorPalette.Surface)
}

// placeOver draws modal on top of the full-screen base, centred above the
// status and hint lines, keeping the base visible around it.
func (a App) placeOver(base, modal string) string {
	lines := strings.Split(base, "\n")
	modalLines := strings.Split(modal, "\n")
	width := lipgloss.Width(modal)
	area := max(len(lines)-2-a.verticalMargin(), len(modalLines))
	x := max((a.width-width)/2, 0)
	y := max((area-len(modalLines))/2, 0)
	for i, line := range modalLines {
		row := y + i
		if row >= len(lines) {
			break
		}
		left := padRight(ansi.Cut(lines[row], 0, x), x)
		right := ansi.Cut(lines[row], x+width, a.width)
		lines[row] = left + line + right
	}
	return strings.Join(lines, "\n")
}
