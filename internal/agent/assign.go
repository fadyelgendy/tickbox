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
