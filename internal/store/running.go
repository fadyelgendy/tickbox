package store

import (
	"context"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// RunningTasks returns every unfinished task across all projects that is
// being worked on: started (in progress), timed, or with an agent at work.
// Tasks with a live timer or agent come first, then by priority.
func (s *Store) RunningTasks(ctx context.Context) ([]model.Task, error) {
	const live = `(EXISTS (SELECT 1 FROM time_entries te WHERE te.task_id=t.id AND te.ended_at IS NULL)
OR EXISTS (SELECT 1 FROM agent_runs ar WHERE ar.task_id=t.id AND ar.status IN ('starting', 'running')))`
	query := `SELECT ` + taskColumns + ` FROM tasks t JOIN projects p ON p.id=t.project_id
WHERE t.status <> 'done' AND (t.status = 'in_progress' OR ` + live + `)
ORDER BY CASE WHEN ` + live + ` THEN 0 ELSE 1 END, t.priority DESC, t.updated_at DESC, t.id DESC`
	rows, err := s.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var tasks []model.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range tasks {
		if err := s.loadTaskRelations(ctx, &tasks[i]); err != nil {
			return nil, err
		}
	}
	return tasks, nil
}
