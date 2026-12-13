-- Agent skills the user picked for a task (for example "frontend-engineer"),
-- one name per line. The agent working on the task is told to use them.
ALTER TABLE tasks ADD COLUMN agent_skills TEXT NOT NULL DEFAULT '';
