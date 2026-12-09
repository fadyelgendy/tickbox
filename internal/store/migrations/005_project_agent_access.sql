-- How much AI agents may do unasked on a project's tasks: 'full' (no
-- permission prompts or sandbox, the default) or 'guarded'.
ALTER TABLE projects ADD COLUMN agent_access TEXT NOT NULL DEFAULT 'full';
