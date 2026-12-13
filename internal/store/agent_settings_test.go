package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestAgentSettingsCRUDAndValidation(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	// Missing row returns defaults.
	got, err := s.AgentSettings(ctx, "claude")
	if err != nil {
		t.Fatalf("AgentSettings() error = %v", err)
	}
	if !got.Enabled || !got.IsDefault() {
		t.Fatalf("default settings = %+v", got)
	}

	bin := filepath.Join(t.TempDir(), "claude-custom")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	saved, err := s.UpdateAgentSettings(ctx, model.AgentSettings{
		AgentID:      "claude",
		Enabled:      true,
		BinaryPath:   bin,
		Model:        " opus ",
		Effort:       "HIGH",
		ExtraArgs:    `--max-budget-usd 5 --append-system-prompt "be concise"`,
		Instructions: "  Always run tests before finishing.  ",
	})
	if err != nil {
		t.Fatalf("UpdateAgentSettings() error = %v", err)
	}
	if saved.BinaryPath != bin || saved.Model != "opus" || saved.Effort != "high" || saved.Instructions != "Always run tests before finishing." {
		t.Fatalf("saved = %+v", saved)
	}

	all, err := s.AllAgentSettings(ctx)
	if err != nil {
		t.Fatalf("AllAgentSettings() error = %v", err)
	}
	if all["claude"] != saved {
		t.Fatalf("all[claude] = %+v, want %+v", all["claude"], saved)
	}

	// Disabling persists cleanly.
	saved.Enabled = false
	if _, err := s.UpdateAgentSettings(ctx, saved); err != nil {
		t.Fatalf("disable error = %v", err)
	}
	reloaded, err := s.AgentSettings(ctx, "claude")
	if err != nil || reloaded.Enabled {
		t.Fatalf("reloaded = %+v, err = %v", reloaded, err)
	}

	// Validation errors.
	if _, err := s.UpdateAgentSettings(ctx, model.AgentSettings{AgentID: "claude", Enabled: true, BinaryPath: filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("missing binary path was accepted")
	}
	if _, err := s.UpdateAgentSettings(ctx, model.AgentSettings{AgentID: "claude", Enabled: true, BinaryPath: t.TempDir()}); err == nil {
		t.Fatal("directory binary path was accepted")
	}
	if _, err := s.UpdateAgentSettings(ctx, model.AgentSettings{AgentID: "claude", Enabled: true, Effort: "ultra"}); err == nil {
		t.Fatal("invalid effort was accepted")
	}
	if _, err := s.UpdateAgentSettings(ctx, model.AgentSettings{AgentID: "claude", Enabled: true, ExtraArgs: `--foo "unclosed`}); err == nil {
		t.Fatal("unclosed quote in extra args was accepted")
	}
	if _, err := s.UpdateAgentSettings(ctx, model.AgentSettings{AgentID: "claude", Enabled: true, Instructions: strings.Repeat("x", MaxAgentRules+1)}); err == nil {
		t.Fatal("oversized instructions accepted")
	}

	// Reset restores defaults.
	if err := s.ResetAgentSettings(ctx, "claude"); err != nil {
		t.Fatalf("ResetAgentSettings() error = %v", err)
	}
	afterReset, err := s.AgentSettings(ctx, "claude")
	if err != nil || !afterReset.IsDefault() {
		t.Fatalf("afterReset = %+v, err = %v", afterReset, err)
	}
}
