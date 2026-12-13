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

// SetSubtaskDone ticks or unticks one subtask of a task. Ticking the last
// open subtask marks the task itself done; completed reports whether it did.
func (s *Store) SetSubtaskDone(ctx context.Context, taskID, subtaskID int64, done bool) (completed bool, err error) {
	value := 0
	if done {
		value = 1
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE subtasks SET done=? WHERE id=? AND task_id=?`, value, subtaskID, taskID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, fmt.Errorf("subtask %d of task %d: %w", subtaskID, taskID, ErrNotFound)
	}
	if _, err = s.DB.ExecContext(ctx, `UPDATE tasks SET updated_at=? WHERE id=?`, timeString(now()), taskID); err != nil {
		return false, err
	}
	if !done {
		return false, nil
	}
	return s.completeIfSubtasksDone(ctx, taskID)
}

// completeIfSubtasksDone marks a task done when it has subtasks and every one
// of them is ticked. It reports whether the task changed. A task whose agent
// is still starting or running stays open: it is completed when the run
// finishes (see settleTaskAfterRun), not while the agent is still at work.
func (s *Store) completeIfSubtasksDone(ctx context.Context, taskID int64) (bool, error) {
	ts := timeString(now())
	res, err := s.DB.ExecContext(ctx, `
UPDATE tasks SET status='done', updated_at=?, completed_at=?, pending_agent=''
WHERE id=? AND status<>'done'
  AND EXISTS(SELECT 1 FROM subtasks WHERE task_id=tasks.id)
  AND NOT EXISTS(SELECT 1 FROM subtasks WHERE task_id=tasks.id AND done=0)
  AND NOT EXISTS(SELECT 1 FROM agent_runs WHERE task_id=tasks.id AND status IN ('starting', 'running'))`, ts, ts, taskID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	return true, s.stopTaskTimer(ctx, taskID)
}

// AgentActive reports whether an agent run on the task is starting or running.
func (s *Store) AgentActive(ctx context.Context, taskID int64) (bool, error) {
	var busy int
	err := s.DB.QueryRowContext(ctx, `
SELECT EXISTS(SELECT 1 FROM agent_runs WHERE task_id=? AND status IN ('starting', 'running'))`, taskID).Scan(&busy)
	return busy == 1, err
}

// allSubtasksDone reports whether a task has subtasks and all are ticked.
func (s *Store) allSubtasksDone(ctx context.Context, taskID int64) (bool, error) {
	var total, open int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(done=0), 0) FROM subtasks WHERE task_id=?`, taskID).Scan(&total, &open)
	return total > 0 && open == 0, err
}

func allDone(subs []model.Subtask) bool {
	for _, sub := range subs {
		if !sub.Done {
			return false
		}
	}
	return len(subs) > 0
}

// TaskOrNotFound is Task with a missing task reported as ErrNotFound.
func (s *Store) TaskOrNotFound(ctx context.Context, id int64) (model.Task, error) {
	task, err := s.Task(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return model.Task{}, fmt.Errorf("task %d: %w", id, ErrNotFound)
	}
	return task, err
}
