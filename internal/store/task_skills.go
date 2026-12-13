package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// SetTaskSkills replaces the agent skills picked for a task. Names are
// cleaned and de-duplicated; an empty list clears them.
func (s *Store) SetTaskSkills(ctx context.Context, taskID int64, skills []string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE tasks SET agent_skills=? WHERE id=?`, joinSkills(skills), taskID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("task %d: %w", taskID, ErrNotFound)
	}
	return nil
}

// joinSkills stores skill names one per line.
func joinSkills(skills []string) string {
	return strings.Join(model.NormalizeSkills(skills), "\n")
}

// splitSkills reads skill names stored by joinSkills.
func splitSkills(raw string) []string {
	return model.NormalizeSkills(strings.Split(raw, "\n"))
}
