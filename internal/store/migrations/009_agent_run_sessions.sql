-- The agent's own session (conversation) ID, so a stopped or interrupted
-- run can be resumed where it left off, and the run it continues.
ALTER TABLE agent_runs ADD COLUMN session_id TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_runs ADD COLUMN resumed_from INTEGER NOT NULL DEFAULT 0;
