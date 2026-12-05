package ui

import (
	"math"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/termcolors"
)

// terminalBackground is set when the palette follows the terminal theme. The
// app then never paints the base background itself, leaving it to the
// terminal so its own background (including any transparency) shows through.
var terminalBackground bool

// UseTerminalTheme switches the palette to one built from the terminal's
// reported colours. It returns false, keeping the built-in palette, when the
// terminal didn't report its foreground and background.
func UseTerminalTheme(colors termcolors.Colors) bool {
	if noColor() || !colors.HasTheme() {
		return false
	}
	applyPalette(paletteFrom(colors))
	terminalBackground = true
	return true
}

// paletteFrom derives every UI colour from the terminal theme: neutrals are
// mixes of its background and foreground, accents are its ANSI colours.
func paletteFrom(colors termcolors.Colors) palette {
	bg, fg := colors.Background, colors.Foreground
	extreme := "#FFFFFF"
	if luminance(bg) > luminance(fg) { // light theme
		extreme = "#000000"
	}
	p := defaultPalette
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
