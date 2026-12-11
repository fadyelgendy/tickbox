-- Several tasks can be timed at once; each task still has at most one
-- running session.
DROP INDEX IF EXISTS idx_time_entries_running;
CREATE UNIQUE INDEX IF NOT EXISTS idx_time_entries_task_running ON time_entries(task_id) WHERE ended_at IS NULL;
