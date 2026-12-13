package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// MaxAgentModel is the longest model identifier accepted.
const MaxAgentModel = 200

// MaxAgentExtraArgs is the longest extra CLI flags string accepted.
const MaxAgentExtraArgs = 2000

// CleanBinaryPath validates an optional custom agent binary path or command.
// An empty value clears the override and uses auto-detection on PATH.
// Paths starting with ~ expand the home folder and must point to an existing
// non-directory file. Bare command names are checked via PATH.
func CleanBinaryPath(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	hasSep := strings.ContainsAny(raw, `/\`) || raw == "~"
	if hasSep {
		path := raw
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
			return "", fmt.Errorf("binary path %s doesn't exist", abs)
		}
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return "", fmt.Errorf("binary path %s is a folder, not an executable", abs)
		}
		return abs, nil
	}
	if _, err := exec.LookPath(raw); err != nil {
		return "", fmt.Errorf("command %q was not found on PATH", raw)
	}
	return raw, nil
}

// AgentSettings returns the stored settings for an agent, or defaults if
// none have been saved yet.
func (s *Store) AgentSettings(ctx context.Context, agentID string) (model.AgentSettings, error) {
	agentID = strings.TrimSpace(agentID)
	cfg := model.DefaultAgentSettings(agentID)
	if agentID == "" {
		return cfg, errors.New("agent ID is required")
	}
	var enabled int
	err := s.DB.QueryRowContext(ctx, `
		SELECT enabled, binary_path, model, effort, extra_args, instructions
		FROM agent_settings
		WHERE agent_id = ?`, agentID).Scan(
		&enabled, &cfg.BinaryPath, &cfg.Model, &cfg.Effort, &cfg.ExtraArgs, &cfg.Instructions,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return model.AgentSettings{}, err
	}
	cfg.Enabled = enabled != 0
	return cfg, nil
}

// AllAgentSettings returns every saved per-agent configuration keyed by
// agent_id. Agents without a row use model.DefaultAgentSettings.
func (s *Store) AllAgentSettings(ctx context.Context) (map[string]model.AgentSettings, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT agent_id, enabled, binary_path, model, effort, extra_args, instructions
		FROM agent_settings`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[string]model.AgentSettings)
	for rows.Next() {
		var cfg model.AgentSettings
		var enabled int
		if err := rows.Scan(&cfg.AgentID, &enabled, &cfg.BinaryPath, &cfg.Model, &cfg.Effort, &cfg.ExtraArgs, &cfg.Instructions); err != nil {
			return nil, err
		}
		cfg.Enabled = enabled != 0
		out[cfg.AgentID] = cfg
	}
	return out, rows.Err()
}

// UpdateAgentSettings validates and saves per-agent configuration.
func (s *Store) UpdateAgentSettings(ctx context.Context, cfg model.AgentSettings) (model.AgentSettings, error) {
	cfg.AgentID = strings.TrimSpace(cfg.AgentID)
	if cfg.AgentID == "" {
		return model.AgentSettings{}, errors.New("agent ID is required")
	}
	bin, err := CleanBinaryPath(cfg.BinaryPath)
	if err != nil {
		return model.AgentSettings{}, err
	}
	cfg.BinaryPath = bin
	cfg.Model = strings.TrimSpace(cfg.Model)
	if len([]rune(cfg.Model)) > MaxAgentModel {
		return model.AgentSettings{}, fmt.Errorf("model name is longer than %d characters", MaxAgentModel)
	}
	if strings.ContainsAny(cfg.Model, "\r\n") {
		return model.AgentSettings{}, errors.New("model name must be a single line")
	}
	effort, ok := model.NormalizeAgentEffort(cfg.Effort)
	if !ok {
		return model.AgentSettings{}, fmt.Errorf("unsupported effort level %q", cfg.Effort)
	}
	cfg.Effort = effort
	cfg.ExtraArgs = strings.TrimSpace(cfg.ExtraArgs)
	if len([]rune(cfg.ExtraArgs)) > MaxAgentExtraArgs {
		return model.AgentSettings{}, fmt.Errorf("extra flags are longer than %d characters", MaxAgentExtraArgs)
	}
	if _, err := model.SplitCLIArgs(cfg.ExtraArgs); err != nil {
		return model.AgentSettings{}, err
	}
	cfg.Instructions = strings.TrimSpace(cfg.Instructions)
	if len([]rune(cfg.Instructions)) > MaxAgentRules {
		return model.AgentSettings{}, fmt.Errorf("default instructions are longer than %d characters", MaxAgentRules)
	}
	enabled := 0
	if cfg.Enabled {
		enabled = 1
	}
	_, err = s.DB.ExecContext(ctx, `
		INSERT INTO agent_settings(agent_id, enabled, binary_path, model, effort, extra_args, instructions, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(agent_id) DO UPDATE SET
			enabled = excluded.enabled,
			binary_path = excluded.binary_path,
			model = excluded.model,
			effort = excluded.effort,
			extra_args = excluded.extra_args,
			instructions = excluded.instructions,
			updated_at = excluded.updated_at`,
		cfg.AgentID, enabled, cfg.BinaryPath, cfg.Model, cfg.Effort, cfg.ExtraArgs, cfg.Instructions, timeString(now()),
	)
	if err != nil {
		return model.AgentSettings{}, err
	}
	return cfg, nil
}

// ResetAgentSettings clears custom settings for an agent, returning it to
// defaults (enabled, auto-detected binary, CLI default options).
func (s *Store) ResetAgentSettings(ctx context.Context, agentID string) error {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return errors.New("agent ID is required")
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM agent_settings WHERE agent_id = ?`, agentID)
	return err
}
