package ui

import (
	"testing"

	"github.com/fadyelgendy/tickbox/internal/termcolors"
)

func TestPaletteFromTerminal(t *testing.T) {
	colors := termcolors.Colors{Foreground: "#C0CAF5", Background: "#1A1B26"}
	colors.ANSI[1], colors.ANSI[2], colors.ANSI[3], colors.ANSI[4], colors.ANSI[5] =
		"#F7768E", "#9ECE6A", "#E0AF68", "#7AA2F7", "#BB9AF7"
	p := paletteFrom(colors)
	if p.Background != "#1A1B26" || p.Text != "#C0CAF5" {
		t.Fatalf("base colours not taken from terminal: %+v", p)
	}
	if p.Accent != "#BB9AF7" || p.Danger != "#F7768E" || p.Low != "#9ECE6A" {
		t.Fatalf("accents not taken from ANSI colours: %+v", p)
	}
	// Neutrals sit between background and foreground, in order.
	order := []string{p.Background, p.Surface, p.Selected, p.Border, p.Muted, p.Text, p.Bright}
	for i := 1; i < len(order); i++ {
		if luminance(order[i]) <= luminance(order[i-1]) {
			t.Fatalf("neutral %d (%s) not brighter than %s", i, order[i], order[i-1])
		}
	}
}

func TestPaletteFromLightTerminal(t *testing.T) {
	p := paletteFrom(termcolors.Colors{Foreground: "#343B58", Background: "#E6E7ED"})
	if p.Accent != lightPalette.Accent {
		t.Fatalf("accent = %s, want the light built-in accent when ANSI colours are missing", p.Accent)
	}
	if luminance(p.Bright) >= luminance(p.Text) || luminance(p.Muted) <= luminance(p.Text) {
		t.Fatalf("light theme neutrals inverted: text %s bright %s muted %s", p.Text, p.Bright, p.Muted)
	}
	if luminance(p.Selected) >= luminance(p.Background) {
		t.Fatalf("selection %s should be darker than background %s", p.Selected, p.Background)
	}
}

func TestPaletteFromBackgroundOnly(t *testing.T) {
	// Some terminals answer the background query but not the foreground.
	p := paletteFrom(termcolors.Colors{Background: "#FFFFFF"})
	if p.Text != lightPalette.Text || p.Background != "#FFFFFF" {
		t.Fatalf("text %s background %s", p.Text, p.Background)
	}
	p = paletteFrom(termcolors.Colors{Background: "#1E1E1E"})
	if p.Text != defaultPalette.Text {
		t.Fatalf("dark background got text %s", p.Text)
	}
}

func TestUseTerminalThemeFallsBackToColorFGBG(t *testing.T) {
	defer func() {
		applyPalette(defaultPalette)
		terminalBackground = false
	}()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORFGBG", "0;15")
	if !UseTerminalTheme(termcolors.Colors{}) || colorPalette.Text != lightPalette.Text {
		t.Fatalf("COLORFGBG light hint ignored: text %s", colorPalette.Text)
	}
	applyPalette(defaultPalette)
	t.Setenv("COLORFGBG", "15;0")
	if UseTerminalTheme(termcolors.Colors{}) || colorPalette.Text != defaultPalette.Text {
		t.Fatalf("dark COLORFGBG should keep the dark palette")
	}
}

func TestThemedTagColor(t *testing.T) {
	defer func() {
		applyPalette(defaultPalette)
		terminalBackground = false
	}()
	colors := termcolors.Colors{Foreground: "#C0CAF5", Background: "#1A1B26"}
	colors.ANSI[1], colors.ANSI[2], colors.ANSI[3], colors.ANSI[4], colors.ANSI[5] =
		"#F7768E", "#9ECE6A", "#E0AF68", "#7AA2F7", "#BB9AF7"
	t.Setenv("TERM", "xterm-256color")
	if !UseTerminalTheme(colors) {
		t.Fatal("UseTerminalTheme refused a complete theme")
	}
	if got := themedTagColor("#f38ba8"); got != "#F7768E" {
		t.Fatalf("danger tag colour = %s", got)
	}
	if got := themedTagColor("#123456"); got != "#123456" {
		t.Fatalf("custom tag colour changed to %s", got)
	}
}
