package ui

import (
	"fmt"
	"image/color"
	"os"
	"regexp"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
)

type palette struct {
	Background string
	Surface    string
	Selected   string
	Border     string
	Accent     string
	Text       string
	Bright     string
	Muted      string
	Danger     string
	Medium     string
	Low        string
	Info       string
}

// defaultPalette is the built-in theme, used when the terminal doesn't
// report its colours (or with --theme builtin).
var defaultPalette = palette{
	Background: "#0B0B10",
	Surface:    "#16161E",
	Selected:   "#2A2B3D",
	Border:     "#3B3D57",
	Accent:     "#B392F0",
	Text:       "#D4D6E4",
	Bright:     "#FFFFFF",
	Muted:      "#8A8FA8",
	Danger:     "#F38BA8",
	Medium:     "#F5C26B",
	Low:        "#7DD3C0",
	Info:       "#8AB4F8",
}

// colorPalette is the active palette; set it with applyPalette.
var colorPalette palette

func init() { applyPalette(defaultPalette) }

// Version is set by cmd/tickbox so the help screen can display the build version.
var Version = "dev"

func noColor() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return true
	}
	terms := []string{"dumb", ""}
	for _, term := range terms {
		if v, ok := os.LookupEnv("TERM"); ok && v == term {
			return true
		}
	}
	return false
}

func c(name string) color.Color {
	if noColor() {
		return lipgloss.NoColor{}
	}
	return lipgloss.Color(name)
}

// Styles are rebuilt by applyPalette whenever the palette changes.
var (
	base,
	textStyle,
	badgeStyle,
	tabStyle,
	tabActiveStyle,
	paneStyle,
	focusedPaneStyle,
	headingStyle,
	accentStyle,
	sectionStyle,
	sectionDangerStyle,
	mutedStyle,
	faintStyle,
	rowBorderStyle,
	brightStyle,
	keyStyle,
	doneStyle,
	doneCheckStyle,
	cursorStyle,
	priorityNoneStyle,
	priorityLowStyle,
	priorityMediumStyle,
	priorityHighStyle,
	modeNormal,
	modeInsert,
	modeHelp,
	errorStyle,
	toastStyle,
	formModalStyle,
	inputLabelStyle,
	inputFocusedLabelStyle,
	inputBorderStyle,
	inputFocusedBorderStyle,
	inputBoxStyle,
	inputFocusedBoxStyle,
	buttonStyle,
	helpOverlayStyle,
	progressStyle lipgloss.Style
)

// applyPalette makes p the active palette and rebuilds every style from it.
func applyPalette(p palette) {
	colorPalette = p
	dimColor = blend(p.Background, p.Muted, 0.35)
	base = lipgloss.NewStyle().Foreground(c(colorPalette.Text))

	textStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Text))

	badgeStyle = lipgloss.NewStyle().
		Background(c(colorPalette.Accent)).
		Foreground(c(colorPalette.Background)).
		Bold(true).
		Padding(0, 1)

	tabStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	tabActiveStyle = lipgloss.NewStyle().
		Foreground(c(colorPalette.Accent)).
		Underline(true).
		Bold(true)

	paneStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Border)).
		Padding(0, 1)

	focusedPaneStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Accent)).
		Padding(0, 1)

	headingStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	accentStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Accent))

	sectionStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	sectionDangerStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Danger))

	mutedStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	faintStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Border))
	rowBorderStyle = lipgloss.NewStyle().Foreground(c(blend(colorPalette.Background, colorPalette.Border, 0.6)))
	brightStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Bright)).Bold(true)
	keyStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Bright))

	doneStyle = lipgloss.NewStyle().
		Foreground(c(colorPalette.Muted)).
		Strikethrough(true)
	doneCheckStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Low))

	cursorStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Accent)).Bold(true)

	priorityNoneStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	priorityLowStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Low))
	priorityMediumStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Medium))
	priorityHighStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Danger))

	modeNormal = lipgloss.NewStyle().Background(c(colorPalette.Accent)).Foreground(c(colorPalette.Background)).Bold(true).Padding(0, 1)
	modeInsert = lipgloss.NewStyle().Background(c(colorPalette.Medium)).Foreground(c(colorPalette.Background)).Bold(true).Padding(0, 1)
	modeHelp = lipgloss.NewStyle().Background(c(colorPalette.Info)).Foreground(c(colorPalette.Background)).Bold(true).Padding(0, 1)

	errorStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Danger)).Bold(true)
	toastStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Low)).Bold(true)

	formModalStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Accent))

	inputLabelStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Muted))
	inputFocusedLabelStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Accent))
	inputBorderStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(c(colorPalette.Border)).
		Padding(0, 1)
	inputFocusedBorderStyle = lipgloss.NewStyle().
		BorderStyle(lipgloss.NormalBorder()).
		BorderBottom(true).
		BorderForeground(c(colorPalette.Accent)).
		Padding(0, 1)
	inputBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Border)).
		Padding(0, 1)
	inputFocusedBoxStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Accent)).
		Padding(0, 1)

	buttonStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Border)).
		Foreground(c(colorPalette.Text)).
		Padding(0, 2)

	helpOverlayStyle = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(colorPalette.Accent)).
		Padding(1, 3)

	progressStyle = lipgloss.NewStyle().Foreground(c(colorPalette.Low))
}

// sgrPattern matches SGR (Select Graphic Rendition) escape sequences.
var sgrPattern = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// paint fills every cell of block with the given background colour. Nested
// lipgloss renders emit full resets that would otherwise drop an outer
// background, so the background is re-applied after every reset.
func paint(block, bg string) string {
	if noColor() {
		return block
	}
	seq := bgSequence(bg)
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		line = sgrPattern.ReplaceAllStringFunc(line, func(m string) string {
			if resetsBackground(m[2 : len(m)-1]) {
				return m + seq
			}
			return m
		})
		lines[i] = seq + line + "\x1b[m"
	}
	return strings.Join(lines, "\n")
}

func resetsBackground(params string) bool {
	if params == "" {
		return true
	}
	parts := strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' })
	if len(parts) == 0 || parts[0] == "0" {
		return true
	}
	for i := 0; i < len(parts); i++ {
		switch parts[i] {
		case "38", "48", "58":
			if i+1 < len(parts) && parts[i+1] == "2" {
				i += 4
			} else if i+1 < len(parts) && parts[i+1] == "5" {
				i += 2
			}
		case "49":
			return true
		}
	}
	return false
}

func bgSequence(hex string) string {
	r, g, b := hexRGB(hex)
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
}

func hexRGB(hex string) (int, int, int) {
	var r, g, b int
	_, _ = fmt.Sscanf(strings.TrimPrefix(hex, "#"), "%02x%02x%02x", &r, &g, &b)
	return r, g, b
}

// blend mixes from towards to by amount (0..1) and returns a hex colour.
func blend(from, to string, amount float64) string {
	r1, g1, b1 := hexRGB(from)
	r2, g2, b2 := hexRGB(to)
	mix := func(a, b int) int { return a + int(float64(b-a)*amount+0.5) }
	return fmt.Sprintf("#%02X%02X%02X", mix(r1, r2), mix(g1, g2), mix(b1, b2))
}

// tint returns a dark, low-contrast version of an accent colour suitable for
// filling the background behind text drawn in that accent.
func tint(accent string) string { return blend(colorPalette.Background, accent, 0.14) }

// dimColor is used for content sitting behind a modal.
var dimColor string

// hint renders "key desc • key desc" with bright keys and muted descriptions.
func hint(pairs ...[2]string) string {
	parts := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		parts = append(parts, keyStyle.Render(pair[0])+" "+mutedStyle.Render(pair[1]))
	}
	return strings.Join(parts, hintSeparator())
}

func hintSeparator() string { return faintStyle.Render(" • ") }

// keyHints renders the help of key bindings like hint does.
func keyHints(bindings []key.Binding) string {
	pairs := make([][2]string, 0, len(bindings))
	for _, b := range bindings {
		pairs = append(pairs, [2]string{b.Help().Key, b.Help().Desc})
	}
	return hint(pairs...)
}

// fitHints drops whole hints from the end of a line made by hint until it
// fits, so none is cut in half. The one for help is kept: it leads to the rest.
func fitHints(line string, width int) string {
	sep := hintSeparator()
	parts := strings.Split(line, sep)
	help := hint([2]string{"?", "help"})
	for len(parts) > 1 && lipgloss.Width(strings.Join(parts, sep)) > width {
		drop := len(parts) - 1
		if parts[drop] == help {
			drop--
		}
		parts = append(parts[:drop], parts[drop+1:]...)
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(strings.Join(parts, sep))
}

// confirmBox renders a prompt such as `Delete "x"?  y yes  n no` as a tinted
// danger box with highlighted keys.
func confirmBox(text string, maxWidth int) string {
	question, _, found := strings.Cut(text, "  y yes")
	room := max(maxWidth-4, 8)
	content := errorStyle.Render(question)
	if found {
		keys := hint([2]string{"y", "yes"}) + "  " + hint([2]string{"n", "no"})
		if lipgloss.Width(question)+2+lipgloss.Width(keys) <= room {
			content += "  " + keys
		} else {
			// Keep the keys visible by moving them under the question.
			content += "\n" + keys
		}
	}
	content = lipgloss.NewStyle().MaxWidth(room).Render(content)
	return tintedBox(content, colorPalette.Danger, 1)
}

// confirmDialog renders a confirmation prompt as a standalone modal: the
// question wraps instead of being cut off, and the keys sit on their own line.
func confirmDialog(text string, screenWidth int) string {
	question, _, _ := strings.Cut(text, "  y yes")
	if screenWidth <= 0 {
		screenWidth = 100
	}
	inner := clamp(screenWidth-12, 20, 56)
	if w := lipgloss.Width(question); w < inner {
		inner = max(w, 24)
	}
	keys := hint([2]string{"y", "yes"}) + "  " + hint([2]string{"n", "no"})
	content := lipgloss.JoinVertical(lipgloss.Left,
		"",
		errorStyle.Width(inner).Render(question),
		"",
		keys,
		"",
	)
	return tintedBox(content, colorPalette.Danger, 2)
}

// tintedBox draws a rounded border in accent and fills only the interior with
// a dark tint of it, so no fill bleeds outside the border line.
func tintedBox(content, accent string, padX int) string {
	inner := paint(lipgloss.NewStyle().Padding(0, padX).Render(content), tint(accent))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c(accent)).
		Render(inner)
}

// toastBox renders the boxed toast used in the help screen sample.
func toastBox(message string, undo bool) string {
	content := toastStyle.Render(message)
	if undo {
		content += "  " + mutedStyle.Render("press ") + keyStyle.Render("u") + mutedStyle.Render(" to undo")
	}
	return tintedBox(content, colorPalette.Low, 1)
}

func priorityStyle(priority int) lipgloss.Style {
	switch priority {
	case 1:
		return priorityLowStyle
	case 2:
		return priorityMediumStyle
	case 3:
		return priorityHighStyle
	default:
		return priorityNoneStyle
	}
}

func tagColor(color string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(themedTagColor(color)))
}
