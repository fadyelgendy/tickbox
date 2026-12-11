-- Inbox is no longer a built-in project: the app opens on Home instead.
-- An empty Inbox is removed; one with tasks stays as an ordinary project.
DELETE FROM projects
WHERE name = 'Inbox' COLLATE NOCASE
  AND NOT EXISTS (SELECT 1 FROM tasks WHERE tasks.project_id = projects.id);
