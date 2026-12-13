package ui

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/logsyntax"
)

// logStyles maps each kind of log span to its style in the active palette.
func logStyles() map[logsyntax.Kind]lipgloss.Style {
	fg := func(name string) lipgloss.Style { return lipgloss.NewStyle().Foreground(c(name)) }
	p := colorPalette
	return map[logsyntax.Kind]lipgloss.Style{
		logsyntax.Text:    fg(p.Text),
		logsyntax.Meta:    fg(p.Accent).Bold(true),
		logsyntax.Note:    fg(p.Muted),
		logsyntax.OK:      fg(p.Low),
		logsyntax.Warn:    fg(p.Medium),
		logsyntax.Error:   fg(p.Danger),
		logsyntax.Tool:    fg(p.Accent).Bold(true),
		logsyntax.Arg:     fg(p.Text),
		logsyntax.Section: fg(p.Accent).Bold(true),
		logsyntax.Command: fg(p.Info),
		logsyntax.Output:  fg(p.Muted),
		logsyntax.Code:    fg(p.Medium),
		logsyntax.Strong:  fg(p.Bright).Bold(true),
		logsyntax.Added:   fg(p.Low),
		logsyntax.Removed: fg(p.Danger),
		logsyntax.Hunk:    fg(p.Info),
	}
}

// highlightLog colours an agent log for the terminal. Logs can be large
// and refresh every second, so each style is rendered once to find the
// escape codes around its text, then wrapped around every span directly.
func highlightLog(content string) string {
	type wrap struct{ open, close string }
	wraps := map[logsyntax.Kind]wrap{}
	for kind, style := range logStyles() {
		open, close, _ := strings.Cut(style.Render("\x00"), "\x00")
		wraps[kind] = wrap{open, close}
	}
	var b strings.Builder
	b.Grow(len(content) * 2)
	for i, line := range logsyntax.Highlight(content) {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, span := range line {
			w := wraps[span.Kind]
			b.WriteString(w.open)
			b.WriteString(span.Text)
			b.WriteString(w.close)
		}
	}
	return b.String()
}
