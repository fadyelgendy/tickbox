package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// Conversation errors.
var (
	ErrChatBusy    = errors.New("the agent is still replying; wait for it or stop it first")
	ErrChatEmpty   = errors.New("the message is empty")
	ErrChatReplied = errors.New("the agent has already replied")
)

const chatColumns = `id, task_id, role, agent, body, status, error, session_id, pid, log_path, created_at, ended_at`

func scanChatMessage(row rowScanner) (model.ChatMessage, error) {
	var m model.ChatMessage
	var role, status string
	var pid, taskID sql.NullInt64
	var created, ended any
	if err := row.Scan(&m.ID, &taskID, &role, &m.Agent, &m.Body, &status, &m.Error, &m.SessionID, &pid, &m.LogPath, &created, &ended); err != nil {
		return m, err
	}
	m.Role, m.Status, m.PID = model.ChatRole(role), model.ChatStatus(status), int(pid.Int64)
	m.TaskID = taskID.Int64
	var err error
	if m.CreatedAt, err = scanTime(created); err != nil {
		return m, err
	}
	m.EndedAt, err = nullableScanTime(ended)
	return m, err
}

// AssistantChat is the task ID of the assistant's conversation, which is
// about no task (task_id NULL in the database).
const AssistantChat int64 = 0

// chatTask is the task_id value for a conversation: NULL for the
// assistant's. Compare with "task_id IS ?" so NULL matches.
func chatTask(taskID int64) any {
	if taskID == AssistantChat {
		return nil
	}
	return taskID
}

func (s *Store) queryChat(ctx context.Context, where string, args ...any) ([]model.ChatMessage, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+chatColumns+` FROM task_messages `+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []model.ChatMessage
	for rows.Next() {
		m, err := scanChatMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ChatMessages returns a task's conversation, oldest first.
func (s *Store) ChatMessages(ctx context.Context, taskID int64) ([]model.ChatMessage, error) {
	return s.queryChat(ctx, `WHERE task_id IS ? ORDER BY id`, chatTask(taskID))
}

// ChatMessage returns one message.
func (s *Store) ChatMessage(ctx context.Context, id int64) (model.ChatMessage, error) {
	m, err := scanChatMessage(s.DB.QueryRowContext(ctx, `SELECT `+chatColumns+` FROM task_messages WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, fmt.Errorf("message %d: %w", id, ErrNotFound)
	}
	return m, err
}

// PendingChatReplies returns every agent reply still being written.
func (s *Store) PendingChatReplies(ctx context.Context) ([]model.ChatMessage, error) {
	return s.queryChat(ctx, `WHERE status='pending' ORDER BY id`)
}

// ChatAgent returns the agent the task's conversation is with, or "" when
// there is no conversation yet.
func (s *Store) ChatAgent(ctx context.Context, taskID int64) (string, error) {
	var agent string
	err := s.DB.QueryRowContext(ctx, `SELECT agent FROM task_messages WHERE task_id IS ? AND role='agent' ORDER BY id DESC LIMIT 1`, chatTask(taskID)).Scan(&agent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return agent, err
}

// ChatSession returns the agent session the task's conversation with agent
// continues, or "" when it has none yet. before excludes later replies.
func (s *Store) ChatSession(ctx context.Context, taskID int64, agent string, before int64) (string, error) {
	var session string
	err := s.DB.QueryRowContext(ctx, `
SELECT session_id FROM task_messages
WHERE task_id IS ? AND role='agent' AND agent=? AND session_id<>'' AND id<?
ORDER BY id DESC LIMIT 1`, chatTask(taskID), agent, before).Scan(&session)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return session, err
}

// SendChatMessage adds the user's message to a task's conversation (or the
// assistant's, with taskID AssistantChat) with
// agent and a pending reply for the agent to write. logPathFor builds the
// reply's log path from its ID. It refuses while an earlier reply is still
// pending, and when the project has no source folder for the agent.
func (s *Store) SendChatMessage(ctx context.Context, taskID int64, agent, body string, logPathFor func(id int64) string) (user, reply model.ChatMessage, err error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return user, reply, ErrChatEmpty
	}
	if strings.TrimSpace(agent) == "" {
		return user, reply, errors.New("agent is required")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return user, reply, err
	}
	defer func() { _ = tx.Rollback() }()
	if taskID != AssistantChat {
		// A task's conversation runs in its project's folder.
		var source string
		err = tx.QueryRowContext(ctx, `SELECT p.source_path FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.id=?`, taskID).Scan(&source)
		if errors.Is(err, sql.ErrNoRows) {
			return user, reply, fmt.Errorf("task %d: %w", taskID, ErrNotFound)
		}
		if err != nil {
			return user, reply, err
		}
		if source == "" {
			return user, reply, ErrNoSource
		}
	}
	var busy int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM task_messages WHERE task_id IS ? AND status='pending')`, chatTask(taskID)).Scan(&busy); err != nil {
		return user, reply, err
	}
	if busy == 1 {
		return user, reply, ErrChatBusy
	}
	created := now()
	res, err := tx.ExecContext(ctx, `INSERT INTO task_messages(task_id, role, agent, body, status, created_at, ended_at) VALUES (?, 'user', ?, ?, 'done', ?, ?)`,
		chatTask(taskID), agent, body, timeString(created), timeString(created))
	if err != nil {
		return user, reply, err
	}
	userID, _ := res.LastInsertId()
	res, err = tx.ExecContext(ctx, `INSERT INTO task_messages(task_id, role, agent, status, created_at) VALUES (?, 'agent', ?, 'pending', ?)`,
		chatTask(taskID), agent, timeString(created))
	if err != nil {
		return user, reply, err
	}
	replyID, _ := res.LastInsertId()
	logPath := logPathFor(replyID)
	if _, err := tx.ExecContext(ctx, `UPDATE task_messages SET log_path=? WHERE id=?`, logPath, replyID); err != nil {
		return user, reply, err
	}
	if err := tx.Commit(); err != nil {
		return user, reply, err
	}
	user = model.ChatMessage{ID: userID, TaskID: taskID, Role: model.ChatUser, Agent: agent, Body: body, Status: model.ChatDone, CreatedAt: created, EndedAt: &created}
	reply = model.ChatMessage{ID: replyID, TaskID: taskID, Role: model.ChatAgent, Agent: agent, Status: model.ChatPending, LogPath: logPath, CreatedAt: created}
	return user, reply, nil
}

// SetChatSession records the agent session a reply was written in, so the
// next message continues it.
func (s *Store) SetChatSession(ctx context.Context, id int64, sessionID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE task_messages SET session_id=? WHERE id=?`, sessionID, id)
	return err
}

// SetChatPID records the runner process writing a reply.
func (s *Store) SetChatPID(ctx context.Context, id int64, pid int) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE task_messages SET pid=? WHERE id=? AND status='pending'`, pid, id)
	return err
}

// FinishChatReply records the agent's reply, or why there isn't one. A
// reply that already finished is left alone, so a stop can't be
// overwritten by the runner finishing late.
func (s *Store) FinishChatReply(ctx context.Context, id int64, status model.ChatStatus, body, errText string) error {
	if status == model.ChatPending {
		return fmt.Errorf("%q is not a finished status", status)
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE task_messages SET status=?, body=?, error=?, ended_at=? WHERE id=? AND status='pending'`,
		string(status), strings.TrimSpace(body), strings.TrimSpace(errText), timeString(now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrChatReplied
	}
	return nil
}

// ClearChat deletes a task's conversation, so the next message starts a
// new one with a fresh agent session. It refuses while a reply is pending.
// It returns the deleted messages' log paths.
func (s *Store) ClearChat(ctx context.Context, taskID int64) ([]string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var busy int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM task_messages WHERE task_id IS ? AND status='pending')`, chatTask(taskID)).Scan(&busy); err != nil {
		return nil, err
	}
	if busy == 1 {
		return nil, ErrChatBusy
	}
	rows, err := tx.QueryContext(ctx, `SELECT log_path FROM task_messages WHERE task_id IS ? AND log_path<>''`, chatTask(taskID))
	if err != nil {
		return nil, err
	}
	var logs []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			_ = rows.Close()
			return nil, err
		}
		logs = append(logs, p)
	}
	_ = rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_messages WHERE task_id IS ?`, chatTask(taskID)); err != nil {
		return nil, err
	}
	return logs, tx.Commit()
}
