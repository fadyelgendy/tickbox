-- Questions agents ask the user while they work: a question to answer, a
-- choice between options, or an action to approve. The agent waits for
-- the answer. options is a JSON array of strings.
CREATE TABLE IF NOT EXISTS agent_questions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    task_id INTEGER NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    run_id INTEGER REFERENCES agent_runs(id) ON DELETE SET NULL,
    kind TEXT NOT NULL DEFAULT 'question' CHECK (kind IN ('question', 'approval')),
    question TEXT NOT NULL,
    detail TEXT NOT NULL DEFAULT '',
    options TEXT NOT NULL DEFAULT '[]',
    allow_text INTEGER NOT NULL DEFAULT 1,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'answered', 'cancelled')),
    answer TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    answered_at TEXT
);

CREATE INDEX IF NOT EXISTS idx_agent_questions_task ON agent_questions(task_id, status);
CREATE INDEX IF NOT EXISTS idx_agent_questions_status ON agent_questions(status);
