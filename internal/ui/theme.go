package ui

import (
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/termcolors"
)

// terminalBackground is set when the palette follows the terminal theme. The
// app then never paints the base background itself, leaving it to the
// terminal so its own background (including any transparency) shows through.
var terminalBackground bool

// lightPalette is the built-in theme for light terminals.
var lightPalette = palette{
	Background: "#FAFAFC",
	Surface:    "#F0F0F5",
	Selected:   "#E2E2EC",
	Border:     "#C3C5D4",
	Accent:     "#7C4DDB",
	Text:       "#2E3040",
	Bright:     "#000000",
	Muted:      "#6B6F85",
	Danger:     "#C8304F",
	Medium:     "#A86A12",
	Low:        "#14806A",
	Info:       "#2F66D0",
}

// UseTerminalTheme switches the palette to one built from the terminal's
// reported colours. When the terminal didn't report its background, the
// COLORFGBG hint (set by some terminals) still selects the light built-in
// palette on light terminals. It returns false if the dark built-in palette
// stays in use.
func UseTerminalTheme(colors termcolors.Colors) bool {
	if noColor() {
		return false
	}
	switch {
	case colors.HasTheme():
		applyPalette(paletteFrom(colors))
	case colorFGBGIsLight():
		applyPalette(lightPalette)
	default:
		return false
	}
	terminalBackground = true
	return true
}

// UseBuiltinTheme selects tickbox's own light or dark palette.
func UseBuiltinTheme(light bool) {
	if light {
		applyPalette(lightPalette)
	} else {
		applyPalette(defaultPalette)
	}
	terminalBackground = false
}

// isLight reports whether a background colour belongs to a light theme.
func isLight(bg string) bool { return luminance(bg) > 0.4 }

// paletteFrom derives every UI colour from the terminal theme: neutrals are
// mixes of its background and foreground, accents are its ANSI colours.
// Colours the terminal didn't report come from the built-in palette that
// matches its background (light or dark).
func paletteFrom(colors termcolors.Colors) palette {
	light := isLight(colors.Background)
	p, extreme := defaultPalette, "#FFFFFF"
	if light {
		p, extreme = lightPalette, "#000000"
	}
	bg, fg := colors.Background, colors.Foreground
	if fg == "" || isLight(fg) == light { // missing, or unreadable on bg
		fg = p.Text
	}
	p.Background = bg
	p.Text = fg
	p.Bright = blend(fg, extreme, 0.6)
	p.Muted = blend(bg, fg, 0.6)
	p.Border = blend(bg, fg, 0.28)
	p.Surface = blend(bg, fg, 0.05)
	p.Selected = blend(bg, fg, 0.13)
	if colors.HasANSI() {
		p.Danger = colors.ANSI[1]
		p.Low = colors.ANSI[2]
		p.Medium = colors.ANSI[3]
		p.Info = colors.ANSI[4]
		p.Accent = colors.ANSI[5]
	}
	return p
}

// colorFGBGIsLight reads COLORFGBG ("fg;bg", set by iTerm2, Konsole, rxvt
// and others): a background of 7 (white) or 9–15 (bright colours except
// grey 8) means a light terminal.
func colorFGBGIsLight() bool {
	value := os.Getenv("COLORFGBG")
	fields := strings.Split(value, ";")
	if value == "" || len(fields) < 2 {
		return false
	}
	bg, err := strconv.Atoi(fields[len(fields)-1])
	return err == nil && (bg == 7 || (bg >= 9 && bg <= 15))
}

// themedTagColor maps the built-in tag colours stored in the database onto
// the matching colours of the active palette, so tags follow the theme too.
func themedTagColor(stored string) string {
	switch strings.ToUpper(stored) {
	case "", defaultPalette.Info:
		return colorPalette.Info
	case defaultPalette.Low:
		return colorPalette.Low
	case defaultPalette.Medium:
		return colorPalette.Medium
	case defaultPalette.Accent:
		return colorPalette.Accent
	case defaultPalette.Danger:
		return colorPalette.Danger
	}
	return stored
}

// luminance is the relative luminance (0 black .. 1 white) of a hex colour.
func luminance(hex string) float64 {
	r, g, b := hexRGB(hex)
	linear := func(v int) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(r) + 0.7152*linear(g) + 0.0722*linear(b)
}
