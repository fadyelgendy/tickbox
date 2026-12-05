package dateparse

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Parse accepts a small practical subset of natural due dates.
// Supported examples: today, tomorrow, today 9am, fri 15:00, in 3d, dec 20.
func Parse(now time.Time, value string) (*time.Time, error) {
	text := strings.TrimSpace(strings.ToLower(value))
	if text == "" {
		return nil, nil
	}
	location := now.Location()
	year, month, day := now.Date()
	hour, minute, second := 17, 0, 0

	setTime := func(part string) error {
		part = strings.TrimSuffix(strings.TrimSpace(part), ".")
		if part == "" {
			return nil
		}
		if strings.HasSuffix(part, "am") || strings.HasSuffix(part, "pm") {
			meridiem := part[len(part)-2:]
			number := strings.TrimSpace(part[:len(part)-2])
			h, _, err := parseHourMinute(number)
			if err != nil {
				return err
			}
			if h < 0 || h > 12 {
				return fmt.Errorf("invalid 12-hour time %q", part)
			}
			if meridiem == "am" {
				if h == 12 {
					h = 0
				}
			} else if h != 12 {
				h += 12
			}
			hour, minute = h, 0
			return nil
		}
		h, m, err := parseHourMinute(part)
		if err != nil {
			return err
		}
		hour, minute = h, m
		return nil
	}

	words := strings.Fields(text)

	// ISO form, optionally with a time: "2026-12-11", "2026-12-11 15:00".
	if date, err := time.ParseInLocation("2006-01-02", words[0], location); err == nil {
		hour, minute = 17, 0
		if len(words) > 1 {
			if err := setTime(strings.Join(words[1:], " ")); err != nil {
				return nil, err
			}
		}
		result := time.Date(date.Year(), date.Month(), date.Day(), hour, minute, 0, 0, location)
		return &result, nil
	}

	var dateWord string
	timePart := ""
	if len(words) >= 2 && (words[0] == "today" || words[0] == "tomorrow" || isWeekday(words[0])) {
		dateWord, timePart = words[0], strings.Join(words[1:], " ")
	} else if len(words) == 1 {
		dateWord = words[0]
	} else if strings.HasPrefix(text, "in ") {
		parts := strings.Fields(text[3:])
		if len(parts) > 2 {
			return nil, fmt.Errorf("cannot parse %q", value)
		}
		days := strings.TrimSuffix(parts[0], "d")
		n, err := strconv.Atoi(days)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid day offset in %q", value)
		}
		target := time.Date(year, month, day, hour, minute, second, 0, location).AddDate(0, 0, n)
		if len(parts) == 2 {
			if err := setTime(parts[1]); err != nil {
				return nil, err
			}
			target = time.Date(target.Year(), target.Month(), target.Day(), hour, minute, second, 0, location)
		}
		target = target.Truncate(time.Minute)
		return &target, nil
	} else {
		// Month-day form, optionally with a time: "dec 20", "dec 20 15:00".
		if len(words) < 2 {
			return nil, fmt.Errorf("cannot parse %q", value)
		}
		targetMonth, ok := monthNumber(words[0])
		if !ok {
			return nil, fmt.Errorf("unknown month %q", words[0])
		}
		dayNumber, err := strconv.Atoi(strings.TrimSuffix(words[1], ","))
		if err != nil || dayNumber < 1 || dayNumber > 31 {
			return nil, fmt.Errorf("invalid day in %q", value)
		}
		targetYear := year
		target := time.Date(targetYear, targetMonth, dayNumber, hour, minute, second, 0, location)
		if target.Before(now.AddDate(0, 0, -1)) {
			targetYear++
			target = time.Date(targetYear, targetMonth, dayNumber, hour, minute, second, 0, location)
		}
		if len(words) > 2 {
			if err := setTime(strings.Join(words[2:], " ")); err != nil {
				return nil, err
			}
			target = time.Date(target.Year(), target.Month(), target.Day(), hour, minute, second, 0, location)
		}
		target = target.Truncate(time.Minute)
		return &target, nil
	}

	switch {
	case dateWord == "today":
	case dateWord == "tomorrow":
		day++
	case isWeekday(dateWord):
		current := int(now.Weekday())
		target := int(weekdayNumber(dateWord))
		offset := (target - current + 7) % 7
		if offset == 0 {
			offset = 7
		}
		day += offset
	default:
		return nil, fmt.Errorf("cannot parse date %q", value)
	}
	if timePart != "" {
		if err := setTime(timePart); err != nil {
			return nil, err
		}
	}
	result := time.Date(year, month, day, hour, minute, second, 0, location).Truncate(time.Minute)
	return &result, nil
}

func parseHourMinute(value string) (int, int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, 0, fmt.Errorf("empty time")
	}
	var hour, minute int
	var err error
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		if len(parts) != 2 {
			return 0, 0, fmt.Errorf("invalid time %q", value)
		}
		hour, err = strconv.Atoi(parts[0])
		if err == nil {
			minute, err = strconv.Atoi(parts[1])
		}
	} else {
		hour, err = strconv.Atoi(value)
	}
	if err != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("invalid time %q", value)
	}
	return hour, minute, nil
}

func isWeekday(value string) bool {
	return weekdayNumber(value) >= 0
}

func weekdayNumber(value string) int {
	switch {
	case strings.HasPrefix(value, "sun"):
		return 0
	case strings.HasPrefix(value, "mon"):
		return 1
	case strings.HasPrefix(value, "tue"):
		return 2
	case strings.HasPrefix(value, "wed"):
		return 3
	case strings.HasPrefix(value, "thu"):
		return 4
	case strings.HasPrefix(value, "fri"):
		return 5
	case strings.HasPrefix(value, "sat"):
		return 6
	default:
		return -1
	}
}

func monthNumber(value string) (time.Month, bool) {
	switch {
	case strings.HasPrefix(value, "jan"):
		return time.January, true
	case strings.HasPrefix(value, "feb"):
		return time.February, true
	case strings.HasPrefix(value, "mar"):
		return time.March, true
	case strings.HasPrefix(value, "apr"):
		return time.April, true
	case strings.HasPrefix(value, "may"):
		return time.May, true
	case strings.HasPrefix(value, "jun"):
		return time.June, true
	case strings.HasPrefix(value, "jul"):
		return time.July, true
	case strings.HasPrefix(value, "aug"):
		return time.August, true
	case strings.HasPrefix(value, "sep"):
		return time.September, true
	case strings.HasPrefix(value, "oct"):
		return time.October, true
	case strings.HasPrefix(value, "nov"):
		return time.November, true
	case strings.HasPrefix(value, "dec"):
		return time.December, true
	default:
		return 0, false
	}
}

// Preview returns a concise local-time rendering used by form hints.
// Format renders t in the unambiguous form Parse accepts back, e.g.
// "2026-12-11 15:00".
func Format(t time.Time) string { return t.Format("2006-01-02 15:04") }

// FormatShort renders t as briefly as possible ("Dec 14 09:00") while still
// parsing back to exactly t relative to now; otherwise it falls back to
// Format's year-qualified form.
func FormatShort(now, t time.Time) string {
	short := t.Format("Jan 2 15:04")
	if parsed, err := Parse(now, short); err == nil && parsed != nil && parsed.Equal(t.Truncate(time.Minute)) {
		return short
	}
	return Format(t)
}

func Preview(t *time.Time) string {
	if t == nil {
		return ""
	}
	if t.Year() != time.Now().Year() {
		return t.Format("Jan 2 2006, 15:04")
	}
	return t.Format("Jan 2, 15:04")
}
