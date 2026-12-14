package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// Agent run errors.
var (
	ErrNoSource      = errors.New("the project has no source location; set it with e in the sidebar")
	ErrAgentBusy     = errors.New("an agent is already working on this task")
	ErrAgentTaskDone = errors.New("task is done; reopen it to assign an agent")
	ErrRunFinished   = errors.New("the agent run has already finished")
	ErrNotResumable  = errors.New("this agent run can't be resumed: it wasn't stopped part way, or its session wasn't recorded")
)

const agentRunColumns = `id, task_id, agent, status, pid, workdir, log_path, summary, error, exit_code, started_at, ended_at, session_id, resumed_from`

func scanAgentRun(row rowScanner) (model.AgentRun, error) {
	var run model.AgentRun
	var status string
	var pid, exitCode sql.NullInt64
	var started, ended any
	if err := row.Scan(&run.ID, &run.TaskID, &run.Agent, &status, &pid, &run.Workdir, &run.LogPath, &run.Summary, &run.Error, &exitCode, &started, &ended, &run.SessionID, &run.ResumedFrom); err != nil {
		return run, err
	}
	run.Status = model.AgentStatus(status)
	run.PID = int(pid.Int64)
	if exitCode.Valid {
		code := int(exitCode.Int64)
		run.ExitCode = &code
	}
	var err error
	if run.StartedAt, err = scanTime(started); err != nil {
		return run, err
	}
	run.EndedAt, err = nullableScanTime(ended)
	run.Resumable = run.CanResume()
	return run, err
}

// AgentRun returns one run.
func (s *Store) AgentRun(ctx context.Context, id int64) (model.AgentRun, error) {
	run, err := scanAgentRun(s.DB.QueryRowContext(ctx, `SELECT `+agentRunColumns+` FROM agent_runs WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return run, fmt.Errorf("agent run %d: %w", id, ErrNotFound)
	}
	return run, err
}

// LatestAgentRun returns the task's most recent run, or nil if it has none.
func (s *Store) LatestAgentRun(ctx context.Context, taskID int64) (*model.AgentRun, error) {
	run, err := scanAgentRun(s.DB.QueryRowContext(ctx, `SELECT `+agentRunColumns+` FROM agent_runs WHERE task_id=? ORDER BY id DESC LIMIT 1`, taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// ActiveAgentRuns returns every run that hasn't finished.
func (s *Store) ActiveAgentRuns(ctx context.Context) ([]model.AgentRun, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+agentRunColumns+` FROM agent_runs WHERE status IN ('starting', 'running') ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []model.AgentRun
	for rows.Next() {
		run, err := scanAgentRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// ProjectAgentSession finds the latest recorded agent session in projectID
// for the given agent and working folder, used when a project is configured
// to reuse the same session across tasks. If another run for the same
// project and agent is currently active (excluding excludeRunID), activeRunID
// is set and sessionID is empty so two concurrent runs don't race on one
// session file.
func (s *Store) ProjectAgentSession(ctx context.Context, projectID int64, agent, workdir string, excludeRunID int64) (sessionID string, activeRunID int64, err error) {
	err = s.DB.QueryRowContext(ctx, `
SELECT r.id
FROM agent_runs r
JOIN tasks t ON t.id = r.task_id
WHERE t.project_id = ?
  AND r.agent = ?
  AND r.id <> ?
  AND r.status IN ('starting', 'running')
ORDER BY r.id DESC
LIMIT 1`, projectID, agent, excludeRunID).Scan(&activeRunID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 0, err
	}
	if activeRunID > 0 {
		return "", activeRunID, nil
	}
	err = s.DB.QueryRowContext(ctx, `
SELECT r.session_id
FROM agent_runs r
JOIN tasks t ON t.id = r.task_id
WHERE t.project_id = ?
  AND r.agent = ?
  AND r.workdir = ?
  AND r.id <> ?
  AND r.session_id <> ''
  AND r.status NOT IN ('starting', 'running')
ORDER BY r.id DESC
LIMIT 1`, projectID, agent, workdir, excludeRunID).Scan(&sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return sessionID, 0, err
}

// StartAgentRun records a new run of agent on a task, in the task's project
// source folder. logPath is built from the new run's ID by logPathFor. It
// refuses when the project has no source location, the task is done, or
// another agent is already working on the task. Agents on different tasks
// of the same project run in parallel, sharing its folder.
func (s *Store) StartAgentRun(ctx context.Context, taskID int64, agent string, logPathFor func(runID int64) string) (model.AgentRun, error) {
	if strings.TrimSpace(agent) == "" {
		return model.AgentRun{}, errors.New("agent is required")
	}
	return s.insertAgentRun(ctx, taskID, agent, "", 0, logPathFor)
}

// ResumeAgentRun records a new run that continues the agent session of an
// earlier run that was stopped or interrupted, with the same agent. The
// same checks as StartAgentRun apply.
func (s *Store) ResumeAgentRun(ctx context.Context, prevID int64, logPathFor func(runID int64) string) (model.AgentRun, error) {
	prev, err := s.AgentRun(ctx, prevID)
	if err != nil {
		return model.AgentRun{}, err
	}
	if prev.Status.Active() {
		return model.AgentRun{}, ErrAgentBusy
	}
	if !prev.CanResume() {
		return model.AgentRun{}, ErrNotResumable
	}
	return s.insertAgentRun(ctx, prev.TaskID, prev.Agent, prev.SessionID, prev.ID, logPathFor)
}

func (s *Store) insertAgentRun(ctx context.Context, taskID int64, agent, sessionID string, resumedFrom int64, logPathFor func(runID int64) string) (model.AgentRun, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.AgentRun{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var projectID int64
	var status, source string
	err = tx.QueryRowContext(ctx, `SELECT t.project_id, t.status, p.source_path FROM tasks t JOIN projects p ON p.id=t.project_id WHERE t.id=?`, taskID).Scan(&projectID, &status, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AgentRun{}, fmt.Errorf("task %d: %w", taskID, ErrNotFound)
	}
	if err != nil {
		return model.AgentRun{}, err
	}
	if model.Status(status) == model.StatusDone {
		return model.AgentRun{}, ErrAgentTaskDone
	}
	if source == "" {
		return model.AgentRun{}, ErrNoSource
	}
	var busy int
	if err := tx.QueryRowContext(ctx, `
SELECT EXISTS(SELECT 1 FROM agent_runs WHERE task_id=? AND status IN ('starting', 'running'))`, taskID).Scan(&busy); err != nil {
		return model.AgentRun{}, err
	}
	if busy == 1 {
		return model.AgentRun{}, ErrAgentBusy
	}
	started := now()
	res, err := tx.ExecContext(ctx, `INSERT INTO agent_runs(task_id, agent, status, workdir, log_path, started_at, session_id, resumed_from) VALUES (?, ?, 'starting', ?, '', ?, ?, ?)`,
		taskID, agent, source, timeString(started), sessionID, resumedFrom)
	if err != nil {
		return model.AgentRun{}, err
	}
	id, _ := res.LastInsertId()
	logPath := logPathFor(id)
	if _, err := tx.ExecContext(ctx, `UPDATE agent_runs SET log_path=? WHERE id=?`, logPath, id); err != nil {
		return model.AgentRun{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.AgentRun{}, err
	}
	return model.AgentRun{ID: id, TaskID: taskID, Agent: agent, Status: model.AgentStarting, Workdir: source, LogPath: logPath, StartedAt: started, SessionID: sessionID, ResumedFrom: resumedFrom}, nil
}

// SetAgentRunSession records the agent's own session ID for a run, so the
// run can be resumed if it is stopped or interrupted.
func (s *Store) SetAgentRunSession(ctx context.Context, id int64, sessionID string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agent_runs SET session_id=? WHERE id=?`, sessionID, id)
	return err
}

// SetAgentRunPID records the runner process supervising a run.
func (s *Store) SetAgentRunPID(ctx context.Context, id int64, pid int) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agent_runs SET pid=? WHERE id=?`, pid, id)
	return err
}

// MarkAgentRunRunning records that the agent process has started, and starts
// the task's timer, moving a to-do task to in progress.
func (s *Store) MarkAgentRunRunning(ctx context.Context, id int64, pid int) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE agent_runs SET status='running', pid=? WHERE id=? AND status IN ('starting', 'running')`, pid, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrRunFinished
	}
	// The task runs while its agent does: start its timer, which also moves
	// a to-do task to in progress.
	var taskID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT task_id FROM agent_runs WHERE id=?`, id).Scan(&taskID); err != nil {
		return err
	}
	if err := s.StartTimer(ctx, taskID); err != nil && !errors.Is(err, ErrTaskDone) {
		return err
	}
	return nil
}

// FinishAgentRun records how a run ended. A run that already finished is
// left alone, so a cancel can't be overwritten by a later failure.
func (s *Store) FinishAgentRun(ctx context.Context, id int64, status model.AgentStatus, summary, errText string, exitCode *int) error {
	if status.Active() {
		return fmt.Errorf("%q is not a finished status", status)
	}
	var code any
	if exitCode != nil {
		code = *exitCode
	}
	res, err := s.DB.ExecContext(ctx, `
UPDATE agent_runs SET status=?, summary=?, error=?, exit_code=?, ended_at=?
WHERE id=? AND status IN ('starting', 'running')`,
		string(status), strings.TrimSpace(summary), strings.TrimSpace(errText), code, timeString(now()), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrRunFinished
	}
	if err := s.cancelRunQuestions(ctx, id); err != nil {
		return err
	}
	return s.settleTaskAfterRun(ctx, id, status)
}

// settleTaskAfterRun keeps a task in step with its agent: once the agent
// stops, for whatever reason, the task's timer stops too, and a run that
// finished its work with every subtask ticked completes the task.
func (s *Store) settleTaskAfterRun(ctx context.Context, runID int64, status model.AgentStatus) error {
	var taskID int64
	if err := s.DB.QueryRowContext(ctx, `SELECT task_id FROM agent_runs WHERE id=?`, runID).Scan(&taskID); err != nil {
		return err
	}
	if _, err := s.StopTimer(ctx, taskID); err != nil {
		return err
	}
	if status == model.AgentNeedsReview {
		_, err := s.completeIfSubtasksDone(ctx, taskID)
		return err
	}
	return nil
}

// SetPendingAgent queues agent to start on a task once it is started, or
// clears the queue when agent is empty.
func (s *Store) SetPendingAgent(ctx context.Context, taskID int64, agent string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE tasks SET pending_agent=? WHERE id=?`, agent, taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %d: %w", taskID, ErrNotFound)
	}
	return nil
}

// TakePendingAgent clears and returns the agent queued on a task, but only
// once the task is in progress. It returns "" when there is nothing to start.
func (s *Store) TakePendingAgent(ctx context.Context, taskID int64) (string, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var agent string
	err = tx.QueryRowContext(ctx, `SELECT pending_agent FROM tasks WHERE id=? AND status='in_progress'`, taskID).Scan(&agent)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && agent == "") {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET pending_agent='' WHERE id=?`, taskID); err != nil {
		return "", err
	}
	return agent, tx.Commit()
}
