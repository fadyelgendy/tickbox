package dateparse

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	now := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"today", "today", "2026-12-05T17:00:00Z"},
		{"today time", "today 9am", "2026-12-05T09:00:00Z"},
		{"tomorrow", "tomorrow", "2026-12-06T17:00:00Z"},
		{"tomorrow time", "tomorrow 9am", "2026-12-06T09:00:00Z"},
		{"weekday", "fri", "2026-12-11T17:00:00Z"},
		{"weekday time", "fri 15:00", "2026-12-11T15:00:00Z"},
		{"offset", "in 3d", "2026-12-08T17:00:00Z"},
		{"month day", "dec 20", "2026-12-20T17:00:00Z"},
		{"month day time", "dec 20 8:15", "2026-12-20T08:15:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(now, tt.in)
			if err != nil {
				t.Fatalf("Parse(%q) returned error: %v", tt.in, err)
			}
			var gotText string
			if got != nil {
				gotText = got.UTC().Format(time.RFC3339)
			}
			if gotText != tt.want {
				t.Fatalf("Parse(%q) = %q, want %q", tt.in, gotText, tt.want)
			}
		})
	}
}

func TestParseInvalid(t *testing.T) {
	now := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.UTC)
	for _, in := range []string{"foo", "in x", "dec 40", "today 99:00"} {
		if got, err := Parse(now, in); err == nil {
			t.Fatalf("Parse(%q) = %v, expected error", in, got)
		}
	}
}

func TestParseISOAndFormatRoundTrip(t *testing.T) {
	now := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.UTC)
	for input, want := range map[string]time.Time{
		"2028-03-14 09:30": time.Date(2028, time.March, 14, 9, 30, 0, 0, time.UTC),
		"2026-12-11":       time.Date(2026, time.December, 11, 17, 0, 0, 0, time.UTC),
		"2027-01-02 3pm":   time.Date(2027, time.January, 2, 15, 0, 0, 0, time.UTC),
	} {
		got, err := Parse(now, input)
		if err != nil || got == nil || !got.Equal(want) {
			t.Fatalf("Parse(%q) = %v, %v; want %v", input, got, err, want)
		}
		back, err := Parse(now, Format(*got))
		if err != nil || !back.Equal(*got) {
			t.Fatalf("round trip of %q = %v, %v", input, back, err)
		}
	}
}

func TestFormatShortRoundTrips(t *testing.T) {
	now := time.Date(2026, time.December, 5, 12, 0, 0, 0, time.UTC)
	cases := map[time.Time]string{
		time.Date(2026, time.December, 14, 9, 0, 0, 0, time.UTC): "Dec 14 09:00",
		time.Date(2027, time.January, 2, 15, 0, 0, 0, time.UTC):  "Jan 2 15:00",
		time.Date(2028, time.March, 1, 8, 30, 0, 0, time.UTC):    "2028-03-01 08:30",
		time.Date(2026, time.November, 1, 8, 0, 0, 0, time.UTC):  "2026-11-01 08:00",
	}
	for when, want := range cases {
		got := FormatShort(now, when)
		if got != want {
			t.Fatalf("FormatShort(%v) = %q, want %q", when, got, want)
		}
		back, err := Parse(now, got)
		if err != nil || !back.Equal(when) {
			t.Fatalf("Parse(%q) = %v, %v; want %v", got, back, err, when)
		}
	}
}
