// Package termcolors asks the terminal for its colour theme: the default
// foreground and background (OSC 10/11) and the 16 ANSI colours (OSC 4).
package termcolors

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
)

// Colors holds the colours the terminal reported, as "#RRGGBB" strings.
// Empty strings are colours the terminal didn't answer for.
type Colors struct {
	Foreground string
	Background string
	ANSI       [16]string
}

// HasTheme reports whether the terminal answered with enough to build a
// theme from: its background, which also says whether the theme is light.
func (c Colors) HasTheme() bool { return c.Background != "" }

// HasANSI reports whether every ANSI colour used for accents was reported.
func (c Colors) HasANSI() bool {
	for _, i := range []int{1, 2, 3, 4, 5} {
		if c.ANSI[i] == "" {
			return false
		}
	}
	return true
}

// queries asks for the foreground, background and the 16 ANSI colours, then
// for Primary Device Attributes. Every terminal answers that last one, so it
// marks the end of the reply and terminals that ignore colour queries cost a
// single round trip instead of the whole timeout.
func queries() []byte {
	var query bytes.Buffer
	query.WriteString("\x1b]10;?\x1b\\\x1b]11;?\x1b\\")
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&query, "\x1b]4;%d;?\x1b\\", i)
	}
	query.WriteString("\x1b[c")
	return query.Bytes()
}

// complete reports whether the terminal has finished answering.
func complete(reply []byte) bool { return deviceAttrs.Match(reply) }

var (
	deviceAttrs = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
	oscColor    = regexp.MustCompile(`\x1b\](10|11|4;(\d+));rgba?:([0-9a-fA-F]+)/([0-9a-fA-F]+)/([0-9a-fA-F]+)`)
)

// Parse extracts colour answers from raw terminal output.
func Parse(reply []byte) Colors {
	var colors Colors
	for _, m := range oscColor.FindAllSubmatch(reply, -1) {
		hex := fmt.Sprintf("#%02X%02X%02X", channel(m[3]), channel(m[4]), channel(m[5]))
		switch string(m[1]) {
		case "10":
			colors.Foreground = hex
		case "11":
			colors.Background = hex
		default:
			if i, err := strconv.Atoi(string(m[2])); err == nil && i >= 0 && i < 16 {
				colors.ANSI[i] = hex
			}
		}
	}
	return colors
}

// channel scales a 1–4 digit hex component (X11 colour spec) to 0–255.
func channel(digits []byte) int {
	if len(digits) > 4 {
		digits = digits[:4]
	}
	v, _ := strconv.ParseUint(string(digits), 16, 32)
	maxV := uint64(1)<<(4*len(digits)) - 1
	return int((v*255 + maxV/2) / maxV)
}
