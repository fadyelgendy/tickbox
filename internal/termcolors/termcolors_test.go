package termcolors

import "testing"

func TestParse(t *testing.T) {
	reply := "\x1b]10;rgb:d4d4/d6d6/e4e4\x1b\\" +
		"\x1b]11;rgb:0b/0b/10\a" +
		"\x1b]4;1;rgb:ffff/0000/8080\x1b\\" +
		"\x1b]4;12;rgb:f/8/0\x1b\\" +
		"\x1b[?62;22c"
	got := Parse([]byte(reply))
	if got.Foreground != "#D4D6E4" || got.Background != "#0B0B10" {
		t.Fatalf("fg/bg = %q %q", got.Foreground, got.Background)
	}
	if got.ANSI[1] != "#FF0080" || got.ANSI[12] != "#FF8800" {
		t.Fatalf("ansi = %q %q", got.ANSI[1], got.ANSI[12])
	}
	if !got.HasTheme() || got.HasANSI() {
		t.Fatalf("HasTheme=%v HasANSI=%v", got.HasTheme(), got.HasANSI())
	}
}

func TestParseNoAnswer(t *testing.T) {
	if got := Parse([]byte("\x1b[?1;2c")); got.HasTheme() {
		t.Fatalf("expected no theme, got %+v", got)
	}
}
