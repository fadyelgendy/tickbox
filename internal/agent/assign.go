package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// StartFunc launches a run of an agent on a task; Start is the real one.
// Callers pass their own so tests can stub it.
type StartFunc func(ctx context.Context, db *store.Store, dbPath string, taskID int64, kindID string) (model.AgentRun, error)

// Assign hands a task to the agent kindID. An agent only works on a started
// task: if the task is in progress the agent starts now, otherwise it is
// queued and starts when the task is started, so the user can still edit
// the task first. It reports whether the agent started.
func Assign(ctx context.Context, db *store.Store, dbPath string, taskID int64, kindID string, start StartFunc) (bool, error) {
	kind, ok := Lookup(kindID)
	if !ok {
		return false, fmt.Errorf("unknown agent %q", kindID)
	}
	if cfg, err := db.AgentSettings(ctx, kind.ID); err == nil && !cfg.Enabled {
		return false, fmt.Errorf("%s is disabled in Agents settings", kind.Name)
	}
	task, err := db.Task(ctx, taskID)
	if err != nil {
		return false, err
	}
	switch {
	case task.Status == model.StatusDone:
		return false, store.ErrAgentTaskDone
	case task.AgentRun != nil && task.AgentRun.Status.Active():
		return false, fmt.Errorf("%s is already working on this task", Name(task.AgentRun.Agent))
	}
	if task.Status == model.StatusInProgress {
		if err := db.SetPendingAgent(ctx, taskID, ""); err != nil {
			return false, err
		}
		_, err := start(ctx, db, dbPath, taskID, kind.ID)
		return err == nil, err
	}
	project, err := db.ProjectByID(ctx, task.ProjectID)
	if err != nil {
		return false, err
	}
	if project.SourcePath == "" {
		return false, store.ErrNoSource
	}
	return false, db.SetPendingAgent(ctx, taskID, kind.ID)
}

// StartPending starts the agent queued on a task, if the task is now in
// progress. It returns the agent's name, or "" if none was queued. If the
// agent can't start it stays queued, so starting the task again retries.
func StartPending(ctx context.Context, db *store.Store, dbPath string, taskID int64, start StartFunc) (string, error) {
	kindID, err := db.TakePendingAgent(ctx, taskID)
	if err != nil || kindID == "" {
		return "", err
	}
	if _, err := start(ctx, db, dbPath, taskID, kindID); err != nil {
		return Name(kindID), errors.Join(err, db.SetPendingAgent(ctx, taskID, kindID))
	}
	return Name(kindID), nil
}

// ResumeFunc continues a stopped or interrupted run; Resume is the real one.
type ResumeFunc func(ctx context.Context, db *store.Store, dbPath string, prev model.AgentRun) (model.AgentRun, error)

// StopFunc ends an active run; Stop is the real one.
type StopFunc func(ctx context.Context, db *store.Store, run model.AgentRun) error

// StartTask starts a task's timer and gets its agent going with it: the
// agent queued on the task starts, or, if the task's last run was stopped
// or interrupted, that run resumes where it left off. It returns the
// agent's name ("" if none) and whether it resumed. The timer runs even if
// the agent can't start.
func StartTask(ctx context.Context, db *store.Store, dbPath string, taskID int64, start StartFunc, resume ResumeFunc) (name string, resumed bool, err error) {
	if err := db.StartTimer(ctx, taskID); err != nil {
		return "", false, err
	}
	if name, err := StartPending(ctx, db, dbPath, taskID, start); err != nil || name != "" {
		return name, false, err
	}
	run, err := db.LatestAgentRun(ctx, taskID)
	if err != nil || run == nil || !run.CanResume() {
		return "", false, err
	}
	if _, err := resume(ctx, db, dbPath, *run); err != nil {
		return Name(run.Agent), true, err
	}
	return Name(run.Agent), true, nil
}

// StopTask stops a task's timer and the agent working on it, which can be
// resumed by starting the task again. It returns the stopped agent's name,
// or "" if no agent was working on the task.
func StopTask(ctx context.Context, db *store.Store, taskID int64, stop StopFunc) (string, error) {
	if _, err := db.StopTimer(ctx, taskID); err != nil {
		return "", err
	}
	run, err := db.LatestAgentRun(ctx, taskID)
	if err != nil || run == nil || !run.Status.Active() {
		return "", err
	}
	if err := stop(ctx, db, *run); err != nil && !errors.Is(err, store.ErrRunFinished) {
		return Name(run.Agent), err
	}
	return Name(run.Agent), nil
}

// StopAllTasks stops every running timer and the agents working on those
// tasks. It returns how many timers were running and the agents stopped.
func StopAllTasks(ctx context.Context, db *store.Store, stop StopFunc) (int, []string, error) {
	entries, err := db.RunningEntries(ctx)
	if err != nil {
		return 0, nil, err
	}
	var names []string
	var errs []error
	for _, e := range entries {
		name, err := StopTask(ctx, db, e.TaskID, stop)
		if name != "" && err == nil {
			names = append(names, name)
		}
		errs = append(errs, err)
	}
	return len(entries), names, errors.Join(errs...)
}
