package store

import (
	"context"
	"database/sql"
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

// RunningEntry returns the session that is currently running, or nil.
func (s *Store) RunningEntry(ctx context.Context) (*model.TimeEntry, error) {
	row := s.DB.QueryRowContext(ctx, `SELECT id, task_id, started_at, ended_at FROM time_entries WHERE ended_at IS NULL LIMIT 1`)
	e, err := scanTimeEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// StartTimer starts a work session on a task, stopping any other running
// session first. A to-do task is moved to in progress. It returns the ID of
// the task whose session was stopped, or 0.
func (s *Store) StartTimer(ctx context.Context, taskID int64) (stopped int64, err error) {
	var status string
	if err := s.DB.QueryRowContext(ctx, `SELECT status FROM tasks WHERE id=?`, taskID).Scan(&status); err != nil {
		return 0, err
	}
	if model.Status(status) == model.StatusDone {
		return 0, ErrTaskDone
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	ts := timeString(now())
	if err = tx.QueryRowContext(ctx, `SELECT task_id FROM time_entries WHERE ended_at IS NULL`).Scan(&stopped); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if stopped == taskID {
		// Already running on this task.
		return 0, tx.Commit()
	}
	if _, err = tx.ExecContext(ctx, `UPDATE time_entries SET ended_at=? WHERE ended_at IS NULL`, ts); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at) VALUES (?, ?)`, taskID, ts); err != nil {
		return 0, err
	}
	if model.Status(status) == model.StatusTodo {
		if _, err = tx.ExecContext(ctx, `UPDATE tasks SET status=?, updated_at=? WHERE id=?`, string(model.StatusInProgress), ts, taskID); err != nil {
			return 0, err
		}
	}
	return stopped, tx.Commit()
}

// StopTimer ends the running session, if any, and returns its task ID or 0.
func (s *Store) StopTimer(ctx context.Context) (int64, error) {
	running, err := s.RunningEntry(ctx)
	if err != nil || running == nil {
		return 0, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE time_entries SET ended_at=? WHERE id=?`, timeString(now()), running.ID)
	return running.TaskID, err
}

func (s *Store) stopTaskTimer(ctx context.Context, taskID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE time_entries SET ended_at=? WHERE task_id=? AND ended_at IS NULL`, timeString(now()), taskID)
	return err
}
