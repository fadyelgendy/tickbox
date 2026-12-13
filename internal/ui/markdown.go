package ui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
)

// mdSegment is a run of text with one style.
type mdSegment struct {
	text  string
	style lipgloss.Style
}

var mdTokenRe = regexp.MustCompile(`(\s+|\S+)`)

// renderNotes renders Markdown notes for the detail panes: headings, lists,
// checklists, code, quotes and inline marks are styled, and everything wraps
// to width. Notes without Markdown read exactly as before.
func renderNotes(text string, width int) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	if width < 8 {
		width = 8
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+2)
	inFence := false
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			out = append(out, "  "+codeBlockStyle().Render(truncate(line, width-2)))
			continue
		}
		if trimmed == "" {
			out = append(out, "")
			continue
		}
		if isMarkdownRule(trimmed) {
			out = append(out, faintStyle.Render(strings.Repeat("─", width)))
			continue
		}
		if heading, ok := markdownHeading(trimmed); ok {
			segs := mdInline(heading, brightStyle)
			out = append(out, wrapStyled(segs, width)...)
			continue
		}
		if strings.HasPrefix(trimmed, ">") {
			quote := strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))
			prefix := accentStyle.Render("│ ") + " "
			prefixWidth := lipgloss.Width(prefix)
			for _, wrapped := range wrapStyled(mdInline(quote, mutedStyle), max(width-prefixWidth, 4)) {
				out = append(out, prefix+wrapped)
			}
			continue
		}
		if task, ok := markdownTask(trimmed); ok {
			box := "[ ]"
			boxStyle := mutedStyle
			textStyle := textStyle
			if task.done {
				box, boxStyle, textStyle = "[x]", doneCheckStyle, doneStyle
			}
			prefix := boxStyle.Render(box) + " "
			prefixWidth := lipgloss.Width(prefix)
			for i, wrapped := range wrapStyled(mdInline(task.text, textStyle), max(width-prefixWidth, 4)) {
				if i == 0 {
					out = append(out, prefix+wrapped)
				} else {
					out = append(out, strings.Repeat(" ", prefixWidth)+wrapped)
				}
			}
			continue
		}
		if bullet := markdownBullet(trimmed); bullet != "" {
			prefix := mutedStyle.Render("•") + " "
			prefixWidth := lipgloss.Width(prefix)
			for i, wrapped := range wrapStyled(mdInline(bullet, textStyle), max(width-prefixWidth, 4)) {
				if i == 0 {
					out = append(out, prefix+wrapped)
				} else {
					out = append(out, strings.Repeat(" ", prefixWidth)+wrapped)
				}
			}
			continue
		}
		if num, ordered, ok := markdownOrdered(trimmed); ok {
			prefix := mutedStyle.Render(num) + " "
			prefixWidth := lipgloss.Width(prefix)
			for i, wrapped := range wrapStyled(mdInline(ordered, textStyle), max(width-prefixWidth, 4)) {
				if i == 0 {
					out = append(out, prefix+wrapped)
				} else {
					out = append(out, strings.Repeat(" ", prefixWidth)+wrapped)
				}
			}
			continue
		}
		out = append(out, wrapStyled(mdInline(line, textStyle), width)...)
	}
	return strings.Join(out, "\n")
}

func codeBlockStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(colorPalette.Accent))
}

func isMarkdownRule(s string) bool {
	if len(s) < 3 {
		return false
	}
	first := s[0]
	if first != '-' && first != '*' && first != '_' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] != first {
			return false
		}
	}
	return true
}

func markdownHeading(s string) (string, bool) {
	level := 0
	for level < len(s) && s[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(s) || s[level] != ' ' {
		return "", false
	}
	heading := strings.TrimSpace(s[level:])
	return heading, heading != ""
}

type mdTask struct {
	text string
	done bool
}

func markdownTask(s string) (mdTask, bool) {
	if !strings.HasPrefix(s, "- [") || len(s) < 5 || s[3] != ' ' && s[3] != 'x' && s[3] != 'X' || s[4] != ']' {
		return mdTask{}, false
	}
	return mdTask{text: strings.TrimSpace(s[5:]), done: s[3] == 'x' || s[3] == 'X'}, true
}

func markdownBullet(s string) string {
	if len(s) < 3 || (s[0] != '-' && s[0] != '*' && s[0] != '+') || s[1] != ' ' {
		return ""
	}
	return strings.TrimSpace(s[2:])
}

func markdownOrdered(s string) (string, string, bool) {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(s) || (s[i] != '.' && s[i] != ')') || i+1 >= len(s) || s[i+1] != ' ' {
		return "", "", false
	}
	return s[:i+1], strings.TrimSpace(s[i+2:]), true
}

// mdInline parses inline Markdown (code spans, links, bold, italic, strike)
// into styled segments. Everything is still plain text in the terminal, so
// markers are dropped and the style carries the meaning.
func mdInline(s string, base lipgloss.Style) []mdSegment {
	var out []mdSegment
	// Code spans first: nothing inside them is interpreted.
	for {
		start := strings.IndexByte(s, '`')
		if start < 0 {
			break
		}
		end := strings.IndexByte(s[start+1:], '`')
		if end < 0 {
			break
		}
		out = append(out, mdEmphasis(s[:start], base)...)
		out = append(out, mdSegment{text: s[start+1 : start+1+end], style: codeBlockStyle()})
		s = s[start+1+end+1:]
	}
	out = append(out, mdEmphasis(s, base)...)
	return out
}

// mdEmphasis handles links, **bold**, *italic*, ~~strike~~, turning markers
// into styles. Underscore emphasis is left alone so snake_case stays intact.
func mdEmphasis(s string, base lipgloss.Style) []mdSegment {
	var out []mdSegment
	for len(s) > 0 {
		// [label](url)
		if strings.HasPrefix(s, "[") {
			if close := strings.IndexByte(s, ']'); close > 0 && close+1 < len(s) && s[close+1] == '(' {
				if end := strings.IndexByte(s[close+2:], ')'); end >= 0 {
					label := s[1:close]
					if label != "" {
						out = append(out, mdSegment{text: label, style: linkStyle()})
					}
					s = s[close+2+end+1:]
					continue
				}
			}
		}
		// **bold**
		if strings.HasPrefix(s, "**") {
			if end := strings.Index(s[2:], "**"); end > 0 {
				out = append(out, mdSegment{text: s[2 : 2+end], style: base.Bold(true).Foreground(c(colorPalette.Bright))})
				s = s[2+end+2:]
				continue
			}
		}
		// ~~strike~~
		if strings.HasPrefix(s, "~~") {
			if end := strings.Index(s[2:], "~~"); end > 0 {
				out = append(out, mdSegment{text: s[2 : 2+end], style: lipgloss.NewStyle().Foreground(c(colorPalette.Muted)).Strikethrough(true)})
				s = s[2+end+2:]
				continue
			}
		}
		// *italic*
		if strings.HasPrefix(s, "*") && !strings.HasPrefix(s, "**") {
			if end := strings.Index(s[1:], "*"); end > 0 {
				out = append(out, mdSegment{text: s[1 : 1+end], style: base.Italic(true)})
				s = s[1+end+1:]
				continue
			}
		}
		// Copy through until the next marker.
		next := len(s)
		for _, marker := range []string{"[", "**", "~~", "*"} {
			if i := strings.Index(s[1:], marker); i >= 0 && i+1 < next {
				next = i + 1
			}
		}
		if next == 0 {
			next = 1
		}
		out = append(out, mdSegment{text: s[:next], style: base})
		s = s[next:]
	}
	return out
}

func linkStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Underline(true)
}

// wrapStyled wraps styled segments to width, measuring rendered widths so
// ANSI sequences don't count.
func wrapStyled(segs []mdSegment, width int) []string {
	if width < 4 {
		width = 4
	}
	var lines []string
	cur := ""
	curWidth := 0
	flush := func() {
		lines = append(lines, strings.TrimRight(cur, " "))
		cur, curWidth = "", 0
	}
	for _, seg := range segs {
		for _, part := range mdTokenRe.FindAllString(seg.text, -1) {
			if part == "" {
				continue
			}
			if strings.TrimSpace(part) == "" {
				if curWidth > 0 {
					cur += " "
					curWidth++
				}
				continue
			}
			rendered := seg.style.Render(part)
			w := lipgloss.Width(rendered)
			if curWidth > 0 && curWidth+w > width {
				flush()
			}
			cur += rendered
			curWidth += w
		}
	}
	flush()
	if len(lines) == 0 {
		lines = []string{""}
	}
	return lines
}
