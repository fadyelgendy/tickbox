-- Whether AI agents run each task in a separate session ('separate', the
-- default, avoiding context poisoning across tasks) or reuse the same
-- session across tasks in the project ('same').
ALTER TABLE projects ADD COLUMN agent_session TEXT NOT NULL DEFAULT 'separate';
