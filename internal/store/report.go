package store

import (
	"context"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// TimeReportRow is the time logged on one task within a report period.
type TimeReportRow struct {
	TaskID   int64
	Title    string
	Project  string
	Status   model.Status
	Sessions int
	// Logged is the time from finished sessions inside the period.
	Logged time.Duration
	// RunningSince is set when the task's timer is running; it is clipped
	// to the start of the period.
	RunningSince *time.Time
}

// Total is the logged time plus the running session measured up to now.
func (r TimeReportRow) Total(now time.Time) time.Duration {
	total := r.Logged
	if r.RunningSince != nil && now.After(*r.RunningSince) {
		total += now.Sub(*r.RunningSince)
	}
	return total
}

// TimeReport totals each task's sessions that overlap [since, now), counting
// only the part of a session inside the period. A zero since covers all
// time. Rows come back in no particular order.
func (s *Store) TimeReport(ctx context.Context, since time.Time) ([]TimeReportRow, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT e.task_id, t.title, p.name, t.status, e.started_at, e.ended_at
FROM time_entries e
JOIN tasks t ON t.id = e.task_id
JOIN projects p ON p.id = t.project_id
ORDER BY e.task_id, e.started_at`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	index := make(map[int64]int)
	var out []TimeReportRow
	for rows.Next() {
		var (
			id                   int64
			title, project       string
			status               string
			startedRaw, endedRaw any
		)
		if err := rows.Scan(&id, &title, &project, &status, &startedRaw, &endedRaw); err != nil {
			return nil, err
		}
		started, err := scanTime(startedRaw)
		if err != nil {
			return nil, err
		}
		ended, err := nullableScanTime(endedRaw)
		if err != nil {
			return nil, err
		}
		if ended != nil && !ended.After(since) {
			continue // finished before the period began
		}
		if started.Before(since) {
			started = since
		}
		i, ok := index[id]
		if !ok {
			i = len(out)
			index[id] = i
			out = append(out, TimeReportRow{TaskID: id, Title: title, Project: project, Status: model.Status(status)})
		}
		row := &out[i]
		row.Sessions++
		if ended == nil {
			start := started
			row.RunningSince = &start
		} else if ended.After(started) {
			row.Logged += ended.Sub(started)
		}
	}
	return out, rows.Err()
}
