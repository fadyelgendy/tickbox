package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// ErrNotFound is returned when a task or subtask doesn't exist.
var ErrNotFound = errors.New("not found")

func (s *Store) taskExists(ctx context.Context, id int64) error {
	var exists int
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks WHERE id=?)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	return nil
}

// AppendNote adds text to the end of a task's notes, separated from what's
// already there by a blank line.
func (s *Store) AppendNote(ctx context.Context, taskID int64, text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("note text is empty")
	}
	if err := s.taskExists(ctx, taskID); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `
UPDATE tasks SET notes = CASE WHEN trim(notes) = '' THEN ? ELSE rtrim(notes, char(10, 13, 32)) || char(10, 10) || ? END,
       updated_at = ?
WHERE id = ?`, text, text, timeString(now()), taskID)
	return err
}

// AddSubtask appends a subtask to a task and returns it.
func (s *Store) AddSubtask(ctx context.Context, taskID int64, title string) (model.Subtask, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return model.Subtask{}, errors.New("subtask title is empty")
	}
	if err := s.taskExists(ctx, taskID); err != nil {
		return model.Subtask{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Subtask{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var position int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(position), -1) + 1 FROM subtasks WHERE task_id=?`, taskID).Scan(&position); err != nil {
		return model.Subtask{}, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO subtasks(task_id, title, done, position) VALUES (?, ?, 0, ?)`, taskID, title, position)
	if err != nil {
		return model.Subtask{}, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?`, timeString(now()), taskID); err != nil {
		return model.Subtask{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Subtask{}, err
	}
	return model.Subtask{ID: id, TaskID: taskID, Title: title, Position: position}, nil
}

// SetSubtaskDone ticks or unticks one subtask of a task.
func (s *Store) SetSubtaskDone(ctx context.Context, taskID, subtaskID int64, done bool) error {
	value := 0
	if done {
		value = 1
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE subtasks SET done=? WHERE id=? AND task_id=?`, value, subtaskID, taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("subtask %d of task %d: %w", subtaskID, taskID, ErrNotFound)
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?`, timeString(now()), taskID)
	return err
}

// TaskOrNotFound is Task with a missing task reported as ErrNotFound.
func (s *Store) TaskOrNotFound(ctx context.Context, id int64) (model.Task, error) {
	task, err := s.Task(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	return task, err
}
