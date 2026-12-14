package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// ErrQuestionClosed is returned when answering a question that was already
// answered, or that the agent stopped waiting for.
var ErrQuestionClosed = errors.New("the agent is no longer waiting for this answer")

const questionColumns = `q.id, q.task_id, COALESCE(q.run_id, 0), COALESCE(r.agent, ''), q.kind, q.question, q.detail, q.options, q.allow_text, q.status, q.answer, q.created_at, q.answered_at`

const questionFrom = ` FROM agent_questions q LEFT JOIN agent_runs r ON r.id = q.run_id `

func scanQuestion(row rowScanner) (model.AgentQuestion, error) {
	var q model.AgentQuestion
	var kind, status, options string
	var created, answered any
	if err := row.Scan(&q.ID, &q.TaskID, &q.RunID, &q.Agent, &kind, &q.Question, &q.Detail, &options, &q.AllowText, &status, &q.Answer, &created, &answered); err != nil {
		return q, err
	}
	q.Kind, q.Status = model.QuestionKind(kind), model.QuestionStatus(status)
	_ = json.Unmarshal([]byte(options), &q.Options)
	var err error
	if q.CreatedAt, err = scanTime(created); err != nil {
		return q, err
	}
	q.AnsweredAt, err = nullableScanTime(answered)
	return q, err
}

func (s *Store) queryQuestions(ctx context.Context, where string, args ...any) ([]model.AgentQuestion, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+questionColumns+questionFrom+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.AgentQuestion
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, q)
	}
	return out, rows.Err()
}

// AskQuestion records a question an agent asks the user about a task, tied
// to the agent run working on the task, if one is. It returns the stored
// question, pending until AnswerQuestion is called.
func (s *Store) AskQuestion(ctx context.Context, q model.AgentQuestion) (model.AgentQuestion, error) {
	q.Question = strings.TrimSpace(q.Question)
	q.Detail = strings.TrimSpace(q.Detail)
	if q.Question == "" {
		return q, errors.New("the question is empty")
	}
	if q.Kind != model.QuestionApproval {
		q.Kind = model.QuestionAsk
	}
	var options []string
	for _, option := range q.Options {
		if option = strings.TrimSpace(option); option != "" {
			options = append(options, option)
		}
	}
	q.Options = options
	if q.Kind == model.QuestionApproval {
		q.Options, q.AllowText = nil, false
	} else if len(q.Options) == 0 {
		q.AllowText = true // nothing to pick from
	}
	var exists bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tasks WHERE id=?)`, q.TaskID).Scan(&exists); err != nil {
		return q, err
	}
	if !exists {
		return q, fmt.Errorf("task %d: %w", q.TaskID, ErrNotFound)
	}
	var runID any
	if q.RunID == 0 {
		var id int64
		err := s.DB.QueryRowContext(ctx, `SELECT id FROM agent_runs WHERE task_id=? AND status IN ('starting', 'running') ORDER BY id DESC LIMIT 1`, q.TaskID).Scan(&id)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return q, err
		}
		q.RunID = id
	}
	if q.RunID > 0 {
		runID = q.RunID
	}
	optionsJSON, _ := json.Marshal(q.Options)
	if q.Options == nil {
		optionsJSON = []byte("[]")
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO agent_questions(task_id, run_id, kind, question, detail, options, allow_text, status, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?)`, q.TaskID, runID, string(q.Kind), q.Question, q.Detail, string(optionsJSON), q.AllowText, timeString(now()))
	if err != nil {
		return q, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return q, err
	}
	return s.Question(ctx, id)
}

// Question returns one question.
func (s *Store) Question(ctx context.Context, id int64) (model.AgentQuestion, error) {
	q, err := scanQuestion(s.DB.QueryRowContext(ctx, `SELECT `+questionColumns+questionFrom+`WHERE q.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return q, fmt.Errorf("question %d: %w", id, ErrNotFound)
	}
	return q, err
}

// PendingQuestion returns the oldest question waiting for an answer on a
// task, or nil if there is none.
func (s *Store) PendingQuestion(ctx context.Context, taskID int64) (*model.AgentQuestion, error) {
	list, err := s.queryQuestions(ctx, `WHERE q.task_id=? AND q.status='pending' ORDER BY q.id LIMIT 1`, taskID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// PendingQuestions returns every question waiting for an answer, oldest
// first.
func (s *Store) PendingQuestions(ctx context.Context) ([]model.AgentQuestion, error) {
	return s.queryQuestions(ctx, `WHERE q.status='pending' ORDER BY q.id`)
}

// AnswerQuestion records the user's answer. A question that isn't pending
// any more gives ErrQuestionClosed.
func (s *Store) AnswerQuestion(ctx context.Context, id int64, answer string) error {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return errors.New("the answer is empty")
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE agent_questions SET status='answered', answer=?, answered_at=? WHERE id=? AND status='pending'`, answer, timeString(now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.Question(ctx, id); err != nil {
			return err
		}
		return ErrQuestionClosed
	}
	return nil
}

// CancelQuestion marks a pending question as no longer awaited, for when
// the agent stops waiting.
func (s *Store) CancelQuestion(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agent_questions SET status='cancelled' WHERE id=? AND status='pending'`, id)
	return err
}

// cancelRunQuestions drops the questions of a run that ended: nobody waits
// for their answers any more.
func (s *Store) cancelRunQuestions(ctx context.Context, runID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agent_questions SET status='cancelled' WHERE run_id=? AND status='pending'`, runID)
	return err
}

// QuestionAlert is a pending question with its task's title, for telling
// the user about it.
type QuestionAlert struct {
	model.AgentQuestion
	TaskTitle string
}

// QuestionsAfter returns the pending questions newer than afterID, oldest
// first, with their tasks' titles.
func (s *Store) QuestionsAfter(ctx context.Context, afterID int64) ([]QuestionAlert, error) {
	list, err := s.queryQuestions(ctx, `WHERE q.status='pending' AND q.id>? ORDER BY q.id`, afterID)
	if err != nil {
		return nil, err
	}
	out := make([]QuestionAlert, 0, len(list))
	for _, q := range list {
		alert := QuestionAlert{AgentQuestion: q}
		_ = s.DB.QueryRowContext(ctx, `SELECT title FROM tasks WHERE id=?`, q.TaskID).Scan(&alert.TaskTitle)
		out = append(out, alert)
	}
	return out, nil
}

// LatestQuestionID is the ID of the newest question ever asked, 0 if none.
func (s *Store) LatestQuestionID(ctx context.Context) (int64, error) {
	var id sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT MAX(id) FROM agent_questions`).Scan(&id)
	return id.Int64, err
}
