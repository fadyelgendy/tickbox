package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// MaxAgentRules is the longest agent rules text accepted, in characters.
const MaxAgentRules = 20000

// ErrSourceNotDir is returned when a project's source path isn't a folder.
var ErrSourceNotDir = errors.New("source location is not a folder")

// CleanSourcePath turns a typed source location into an absolute, clean
// path. A leading ~ means the home folder. An empty value clears the
// setting. The folder must exist.
func CleanSourcePath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home folder: %w", err)
		}
		path = filepath.Join(home, path[1:])
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("source location %s doesn't exist", abs)
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: %s", ErrSourceNotDir, abs)
	}
	return abs, nil
}

// UpdateProjectSettings sets where a project's source code lives, the
// rules AI agents must follow on its tasks, how much they may do unasked,
// and whether tasks run in separate or shared agent sessions.
func (s *Store) UpdateProjectSettings(ctx context.Context, id int64, sourcePath, agentRules string, access model.AgentAccess, session model.AgentSession) (string, error) {
	source, err := CleanSourcePath(sourcePath)
	if err != nil {
		return "", err
	}
	agentRules = strings.TrimSpace(agentRules)
	if len([]rune(agentRules)) > MaxAgentRules {
		return "", fmt.Errorf("agent rules are longer than %d characters", MaxAgentRules)
	}
	access = model.ParseAgentAccess(string(access))
	session = model.ParseAgentSession(string(session))
	res, err := s.DB.ExecContext(ctx, `UPDATE projects SET source_path=?, agent_rules=?, agent_access=?, agent_session=? WHERE id=?`, source, agentRules, string(access), string(session), id)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", fmt.Errorf("project %d not found", id)
	}
	return source, nil
}
