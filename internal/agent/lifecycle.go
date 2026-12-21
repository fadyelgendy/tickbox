package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// LogDir is where run logs for the database at dbPath are kept.
func LogDir(dbPath string) string { return filepath.Join(filepath.Dir(dbPath), "agent-logs") }

func logPath(dbPath string, runID int64) string {
	return filepath.Join(LogDir(dbPath), fmt.Sprintf("run-%d.log", runID))
}

// executable is the tickbox binary that runs `agent-run` and `mcp`.
// Tests replace it.
var executable = os.Executable

// Start records a run of the agent kindID on a task and launches a
// detached runner for it, which keeps going after tickbox exits.
func Start(ctx context.Context, db *store.Store, dbPath string, taskID int64, kindID string) (model.AgentRun, error) {
	kind, ok := Lookup(kindID)
	if !ok {
		return model.AgentRun{}, fmt.Errorf("unknown agent %q", kindID)
	}
	cfg, err := db.AgentSettings(ctx, kind.ID)
	if err != nil {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	if !cfg.Enabled {
		return model.AgentRun{}, fmt.Errorf("%s is disabled in Agents settings", kind.Name)
	}
	if kind.ResolvePath(cfg.BinaryPath) == "" {
		if cfg.BinaryPath != "" {
			return model.AgentRun{}, fmt.Errorf("%s binary %q was not found", kind.Name, cfg.BinaryPath)
		}
		return model.AgentRun{}, fmt.Errorf("%s isn't installed: %q was not found on PATH", kind.Name, kind.Binary)
	}
	exe, err := executable()
	if err != nil {
		return model.AgentRun{}, fmt.Errorf("find tickbox binary: %w", err)
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return model.AgentRun{}, err
	}
	run, err := db.StartAgentRun(ctx, taskID, kind.ID, func(id int64) string { return logPath(absDB, id) })
	if err != nil {
		return model.AgentRun{}, err
	}
	pid, err := launch(exe, "agent-run", absDB, run.ID, run.LogPath)
	if err != nil {
		_ = db.FinishAgentRun(ctx, run.ID, model.AgentFailed, "", "couldn't start the runner: "+err.Error(), nil)
		return model.AgentRun{}, err
	}
	run.PID = pid
	return run, db.SetAgentRunPID(ctx, run.ID, pid)
}

// Resume starts a new run that continues the agent session of prev, a run
// that was stopped or interrupted, so the agent picks up where it left off
// instead of starting over.
func Resume(ctx context.Context, db *store.Store, dbPath string, prev model.AgentRun) (model.AgentRun, error) {
	kind, ok := Lookup(prev.Agent)
	if !ok {
		return model.AgentRun{}, fmt.Errorf("unknown agent %q", prev.Agent)
	}
	cfg, err := db.AgentSettings(ctx, kind.ID)
	if err != nil {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	if !cfg.Enabled {
		return model.AgentRun{}, fmt.Errorf("%s is disabled in Agents settings", kind.Name)
	}
	if kind.ResolvePath(cfg.BinaryPath) == "" {
		if cfg.BinaryPath != "" {
			return model.AgentRun{}, fmt.Errorf("%s binary %q was not found", kind.Name, cfg.BinaryPath)
		}
		return model.AgentRun{}, fmt.Errorf("%s isn't installed: %q was not found on PATH", kind.Name, kind.Binary)
	}
	exe, err := executable()
	if err != nil {
		return model.AgentRun{}, fmt.Errorf("find tickbox binary: %w", err)
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return model.AgentRun{}, err
	}
	if err := db.SetPendingAgent(ctx, prev.TaskID, ""); err != nil {
		return model.AgentRun{}, err
	}
	run, err := db.ResumeAgentRun(ctx, prev.ID, func(id int64) string { return logPath(absDB, id) })
	if err != nil {
		return model.AgentRun{}, err
	}
	pid, err := launch(exe, "agent-run", absDB, run.ID, run.LogPath)
	if err != nil {
		_ = db.FinishAgentRun(ctx, run.ID, model.AgentFailed, "", "couldn't start the runner: "+err.Error(), nil)
		return model.AgentRun{}, err
	}
	run.PID = pid
	return run, db.SetAgentRunPID(ctx, run.ID, pid)
}

// launch starts `tickbox <sub> --db dbPath id` (agent-run or chat-run)
// detached from this process. Anything the runner prints goes to logFile.
func launch(exe, sub, dbPath string, id int64, logFile string) (int, error) {
	if err := os.MkdirAll(filepath.Dir(logFile), 0o755); err != nil {
		return 0, err
	}
	out, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() { _ = out.Close() }() // the runner has its own copy
	cmd := exec.Command(exe, sub, "--db", dbPath, strconv.FormatInt(id, 10))
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = detachAttrs()
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	// Reap the runner when it exits so it doesn't linger as a zombie while
	// tickbox is open.
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}

// Stop ends an active run and marks it cancelled.
func Stop(ctx context.Context, db *store.Store, run model.AgentRun) error {
	if !run.Status.Active() {
		return store.ErrRunFinished
	}
	if run.PID > 0 {
		if err := stopProcess(run.PID); err != nil {
			return fmt.Errorf("stop agent: %w", err)
		}
	}
	err := db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped by you.", nil)
	if errors.Is(err, store.ErrRunFinished) {
		return nil // it finished on its own meanwhile
	}
	return err
}

// startGrace is how long a run may wait for its runner to report in.
const startGrace = time.Minute

// ReapStale marks runs and conversation replies whose runner is gone, for
// example after a crash or a reboot, as failed. It returns how many it
// marked.
func ReapStale(ctx context.Context, db *store.Store) (int, error) {
	runs, err := db.ActiveAgentRuns(ctx)
	if err != nil {
		return 0, err
	}
	reaped := 0
	for _, run := range runs {
		reason := ""
		switch {
		case run.PID > 0 && !alive(run.PID):
			reason = "The agent process ended unexpectedly. See the log for details."
		case run.PID == 0 && time.Since(run.StartedAt) > startGrace:
			reason = "The agent never started."
		}
		if reason == "" {
			continue
		}
		if err := db.FinishAgentRun(ctx, run.ID, model.AgentFailed, "", reason, nil); err == nil {
			reaped++
		}
	}
	return reaped + reapStaleChats(ctx, db), nil
}
