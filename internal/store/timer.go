package store

import (
	"context"
	"errors"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// ErrTaskDone is returned when starting the timer on a completed task.
var ErrTaskDone = errors.New("task is done; reopen it to track time")

// TimeEntries returns a task's work sessions, oldest first.
func (s *Store) TimeEntries(ctx context.Context, taskID int64) ([]model.TimeEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, task_id, started_at, ended_at FROM time_entries WHERE task_id=? ORDER BY started_at, id`, taskID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.TimeEntry
	for rows.Next() {
		e, err := scanTimeEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func scanTimeEntry(r rowScanner) (model.TimeEntry, error) {
	var e model.TimeEntry
	var started, ended any
	if err := r.Scan(&e.ID, &e.TaskID, &started, &ended); err != nil {
		return e, err
	}
	var err error
	if e.StartedAt, err = scanTime(started); err != nil {
		return e, err
	}
	e.EndedAt, err = nullableScanTime(ended)
	return e, err
}

// RunningEntries returns the sessions that are currently running, oldest
// first. Several tasks can be timed at once.
func (s *Store) RunningEntries(ctx context.Context) ([]model.TimeEntry, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, task_id, started_at, ended_at FROM time_entries WHERE ended_at IS NULL ORDER BY started_at, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.TimeEntry
	for rows.Next() {
		e, err := scanTimeEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// StartTimer starts a work session on a task. Other running sessions keep
// running, so several tasks can be worked on in parallel. A to-do task is
// moved to in progress. Starting a task that is already running does
// nothing.
func (s *Store) StartTimer(ctx context.Context, taskID int64) (err error) {
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT status FROM tasks WHERE id=?`, taskID).Scan(&status); err != nil {
		return err
	}
	if model.Status(status) == model.StatusDone {
		return ErrTaskDone
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	ts := timeString(now())
	var running bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM time_entries WHERE task_id=? AND ended_at IS NULL)`, taskID).Scan(&running); err != nil {
		return err
	}
	if running {
		return tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, taskID, ts); err != nil {
		return err
	}
	if model.Status(status) == model.StatusTodo {
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET status=?, updated_at=? WHERE id=?`, string(model.StatusInProgress), ts, taskID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// StopTimer ends a task's running session, if any. It reports whether one
// was running.
func (s *Store) StopTimer(ctx context.Context, taskID int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE time_entries SET ended_at=? WHERE task_id=? AND ended_at IS NULL`, timeString(now()), taskID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// StopAllTimers ends every running session and returns how many there were.
func (s *Store) StopAllTimers(ctx context.Context) (int, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE time_entries SET ended_at=? WHERE ended_at IS NULL`, timeString(now()))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

func (s *Store) stopTaskTimer(ctx context.Context, taskID int64) error {
	_, err := s.StopTimer(ctx, taskID)
	return err
}
