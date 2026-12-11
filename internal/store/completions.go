package store

import (
	"context"
	"time"
)

// Completions summarises finished work: tasks marked done and agent runs
// that ended (ready for review or failed). Comparing it over time tells
// whether something finished since, whichever process did it.
type Completions struct {
	Latest time.Time // zero if nothing has finished
	Count  int
}

// After reports whether c has work finished since earlier. Times are kept
// to the second, so the count catches two completions within one second.
// Reopening a task lowers both, which is not a completion.
func (c Completions) After(earlier Completions) bool {
	if c.Latest.Equal(earlier.Latest) {
		return c.Count > earlier.Count
	}
	return c.Latest.After(earlier.Latest)
}

// Completions returns the summary of finished tasks and agent runs.
func (s *Store) Completions(ctx context.Context) (Completions, error) {
	var (
		task, run           any
		taskCount, runCount int
	)
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT MAX(completed_at) FROM tasks WHERE status='done' AND completed_at IS NOT NULL),
		(SELECT COUNT(*) FROM tasks WHERE status='done'),
		(SELECT MAX(ended_at) FROM agent_runs WHERE status IN ('needs_review', 'failed') AND ended_at IS NOT NULL),
		(SELECT COUNT(*) FROM agent_runs WHERE status IN ('needs_review', 'failed'))`).Scan(&task, &taskCount, &run, &runCount)
	if err != nil {
		return Completions{}, err
	}
	out := Completions{Count: taskCount + runCount}
	for _, value := range []any{task, run} {
		t, err := nullableScanTime(value)
		if err != nil {
			return Completions{}, err
		}
		if t != nil && t.After(out.Latest) {
			out.Latest = *t
		}
	}
	return out, nil
}
