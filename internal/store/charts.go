package store

import (
	"context"
	"time"
)

// ChartDays is how many days Home's activity charts cover, today included.
const ChartDays = 14

// DayActivity is one day on Home's activity charts.
type DayActivity struct {
	Date time.Time `json:"date"` // local midnight
	// Done counts tasks finished that day.
	Done int `json:"done"`
	// Created counts tasks added that day.
	Created int `json:"created"`
	// Tracked is the time logged that day, in seconds. A session that
	// spans midnight is split between the days.
	Tracked int64 `json:"tracked"`
}

// Charts is what Home's charts show.
type Charts struct {
	// Days runs from ChartDays-1 days ago to today, oldest first.
	Days []DayActivity `json:"days"`
	// OpenByPriority counts the open tasks of each priority, none to high.
	OpenByPriority [4]int `json:"openByPriority"`
}

// HomeCharts collects the activity of the last ChartDays days, in local
// time, and the open tasks by priority.
func (s *Store) HomeCharts(ctx context.Context, now time.Time) (Charts, error) {
	now = now.Local()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	first := today.AddDate(0, 0, -(ChartDays - 1))
	charts := Charts{Days: make([]DayActivity, ChartDays)}
	for i := range charts.Days {
		charts.Days[i].Date = first.AddDate(0, 0, i)
	}
	// dayIndex is the chart day t falls on, or -1 outside the charts.
	dayIndex := func(t time.Time) int {
		t = t.In(now.Location())
		day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
		for i, d := range charts.Days {
			if d.Date.Equal(day) {
				return i
			}
		}
		return -1
	}
	// Timestamps are stored in UTC; a day early is a safe lower bound for
	// the string comparison, and dayIndex drops what falls before.
	since := timeString(first.AddDate(0, 0, -1))

	count := func(query string, add func(day *DayActivity)) error {
		rows, err := s.DB.QueryContext(ctx, query, since)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var value any
			if err := rows.Scan(&value); err != nil {
				return err
			}
			t, err := scanTime(value)
			if err != nil {
				continue
			}
			if i := dayIndex(t); i >= 0 {
				add(&charts.Days[i])
			}
		}
		return rows.Err()
	}
	if err := count(`SELECT completed_at FROM tasks WHERE status='done' AND completed_at IS NOT NULL AND completed_at >= ?`, func(d *DayActivity) { d.Done++ }); err != nil {
		return charts, err
	}
	if err := count(`SELECT created_at FROM tasks WHERE created_at >= ?`, func(d *DayActivity) { d.Created++ }); err != nil {
		return charts, err
	}

	rows, err := s.DB.QueryContext(ctx, `SELECT started_at, ended_at FROM time_entries WHERE ended_at IS NULL OR ended_at >= ?`, since)
	if err != nil {
		return charts, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var startValue, endValue any
		if err := rows.Scan(&startValue, &endValue); err != nil {
			return charts, err
		}
		start, err := scanTime(startValue)
		if err != nil {
			continue
		}
		end := now
		if endValue != nil {
			if end, err = scanTime(endValue); err != nil {
				continue
			}
		}
		for i, d := range charts.Days {
			from, to := d.Date, d.Date.AddDate(0, 0, 1)
			if start.After(from) {
				from = start
			}
			if end.Before(to) {
				to = end
			}
			if to.After(from) {
				charts.Days[i].Tracked += int64(to.Sub(from) / time.Second)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return charts, err
	}

	prio, err := s.DB.QueryContext(ctx, `SELECT priority, COUNT(*) FROM tasks WHERE status <> 'done' GROUP BY priority`)
	if err != nil {
		return charts, err
	}
	defer func() { _ = prio.Close() }()
	for prio.Next() {
		var p, n int
		if err := prio.Scan(&p, &n); err != nil {
			return charts, err
		}
		if p >= 0 && p < len(charts.OpenByPriority) {
			charts.OpenByPriority[p] += n
		}
	}
	return charts, prio.Err()
}
