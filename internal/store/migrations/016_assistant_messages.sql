-- The assistant: conversations with an AI agent outside of any task live in
-- task_messages too, with no task (task_id NULL). SQLite can't drop NOT NULL
-- from a column, so the table is rebuilt.
CREATE TABLE task_messages_new (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER REFERENCES tasks(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('user', 'agent')),
    agent TEXT NOT NULL DEFAULT '',
    body TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'done' CHECK (status IN ('pending', 'done', 'failed', 'cancelled')),
    error TEXT NOT NULL DEFAULT '',
    session_id TEXT NOT NULL DEFAULT '',
    pid INTEGER,
    log_path TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    ended_at TEXT
);

INSERT INTO task_messages_new(id, task_id, role, agent, body, status, error, session_id, pid, log_path, created_at, ended_at)
SELECT id, task_id, role, agent, body, status, error, session_id, pid, log_path, created_at, ended_at FROM task_messages;

DROP TABLE task_messages;
ALTER TABLE task_messages_new RENAME TO task_messages;

CREATE INDEX IF NOT EXISTS idx_task_messages_task ON task_messages(task_id, id);
CREATE INDEX IF NOT EXISTS idx_task_messages_status ON task_messages(status);
