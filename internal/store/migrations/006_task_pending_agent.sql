-- The agent queued to work on a task once the task is started, so the
-- user can still edit it before handing it over. Empty when none.
ALTER TABLE tasks ADD COLUMN pending_agent TEXT NOT NULL DEFAULT '';
