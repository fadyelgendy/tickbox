-- Settings for AI agents working on a project's tasks: the folder holding
-- the project's source code, and rules the agent must follow.
ALTER TABLE projects ADD COLUMN source_path TEXT NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN agent_rules TEXT NOT NULL DEFAULT '';
