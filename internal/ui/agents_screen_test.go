package ui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestAgentsScreenListingAndInstall(t *testing.T) {
	app, _ := newTestApp(t)
	installed := map[string]bool{"claude": true}
	oldInstalled, oldPath, oldOpen := agentInstalled, agentPath, openURL
	agentInstalled = func(k agent.Kind) bool { return installed[k.ID] }
	agentPath = func(k agent.Kind) string {
		if installed[k.ID] {
			return "/usr/local/bin/" + k.Binary
		}
		return ""
	}
	var opened []string
	openURL = func(raw string) error {
		opened = append(opened, raw)
		return nil
	}
	t.Cleanup(func() {
		agentInstalled, agentPath, openURL = oldInstalled, oldPath, oldOpen
	})

	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	// Focus sidebar and move up from Inbox to Agents.
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app, cmd := appUpdate(t, app, specialKey(tea.KeyUp))
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if !app.isAgents() {
		t.Fatalf("project = %d, want sidebarAgents", app.project)
	}

	// Agents keeps the sidebar visible and drops the task detail pane.
	sidebarWidth, _, detailWidth, _ := app.paneGeometry()
	if sidebarWidth == 0 || detailWidth != 0 {
		t.Fatalf("paneGeometry on Agents = sidebar %d detail %d, want sidebar > 0 and detail == 0", sidebarWidth, detailWidth)
	}

	// Deleting or renaming Agents in the sidebar is refused.
	app = applyUpdate(t, app, keyPress("d", 'd'))
	if app.confirmText != "" || !strings.Contains(app.errorText, "Agents can't be deleted") {
		t.Fatalf("deleting Agents not refused: confirm=%q err=%q", app.confirmText, app.errorText)
	}
	app = applyUpdate(t, app, keyPress("r", 'r'))
	if app.projectEdit != projectEditNone {
		t.Fatal("renaming Agents was not refused")
	}

	// Enter on Agents in the sidebar focuses the Agents screen.
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if app.focus != paneList {
		t.Fatalf("focus = %v, want paneList", app.focus)
	}

	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"◈ Agents", "1/2", "AGENTS", "1/2 installed", "Claude Code", "✓ Installed", "/usr/local/bin/claude", "Codex", "↗ Install", "developers.openai.com/codex/cli"} {
		if !strings.Contains(view, want) {
			t.Fatalf("Agents screen missing %q:\n%s", want, view)
		}
	}

	// Pressing enter on an already-installed agent tells the user instead of opening install.
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if len(opened) != 0 || !strings.Contains(app.toast, "already installed") {
		t.Fatalf("enter on installed agent: opened=%v toast=%q", opened, app.toast)
	}

	// Move down to Codex (not installed) and press enter to open its installation webpage.
	app = applyUpdate(t, app, keyPress("j", 'j'))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	codex, _ := agent.Lookup("codex")
	if len(opened) != 1 || opened[0] != codex.InstallURL {
		t.Fatalf("opened = %v, want [%q]", opened, codex.InstallURL)
	}
	if !strings.Contains(app.toast, "Opened Codex installation page") {
		t.Fatalf("toast = %q", app.toast)
	}

	// Once Codex is installed, pressing r refreshes and shows 2/2 installed.
	installed["codex"] = true
	app = applyUpdate(t, app, keyPress("r", 'r'))
	if !strings.Contains(app.toast, "2 of 2 agents installed") {
		t.Fatalf("refresh toast = %q", app.toast)
	}
	view = ansi.Strip(app.View().Content)
	if strings.Contains(view, "↗ Install") || !strings.Contains(view, "2/2 installed") {
		t.Fatalf("after install view still shows install button:\n%s", view)
	}

	// Pressing o still opens the agent's webpage when desired.
	app = applyUpdate(t, app, keyPress("o", 'o'))
	if len(opened) != 2 || opened[1] != codex.InstallURL {
		t.Fatalf("o opened = %v, want second open of %q", opened, codex.InstallURL)
	}

	// Tab toggles directly back to the sidebar (skipping detail pane).
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	if app.focus != paneSidebar {
		t.Fatalf("tab focus = %v, want paneSidebar", app.focus)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	if app.focus != paneList {
		t.Fatalf("second tab focus = %v, want paneList", app.focus)
	}
}

func TestAgentsScreenFitsTerminalSizes(t *testing.T) {
	app, _ := newTestApp(t)
	app.project = sidebarAgents
	app.focus = paneList
	for _, size := range [][2]int{{60, 16}, {80, 22}, {120, 34}, {180, 45}} {
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := app.View().Content
		lines := strings.Split(view, "\n")
		if len(lines) != size[1] {
			t.Fatalf("at %v got %d lines, want %d", size, len(lines), size[1])
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w != size[0] {
				t.Fatalf("at %v line %d is %d wide, want %d", size, i, w, size[0])
			}
		}
		plain := ansi.Strip(view)
		if !strings.Contains(plain, "Claude Code") || !strings.Contains(plain, "Codex") {
			t.Fatalf("at %v missing agents:\n%s", size, plain)
		}
	}
}

func TestAgentsScreenSettingsDialog(t *testing.T) {
	app, db := newTestApp(t)
	oldInstalled := agentInstalled
	agentInstalled = func(k agent.Kind) bool { return k.ID == "claude" }
	t.Cleanup(func() { agentInstalled = oldInstalled })
	app.project = sidebarAgents
	app.focus = paneList
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	// s opens the settings dialog for the selected agent.
	app = applyUpdate(t, app, keyPress("s", 's'))
	if !app.agentCfg.open || app.agentCfg.kind.ID != "claude" {
		t.Fatalf("agentCfg = %+v, want open for claude", app.agentCfg)
	}
	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"Claude Code settings", "ENABLED", "BINARY PATH", "MODEL", "REASONING EFFORT", "EXTRA CLI FLAGS", "DEFAULT INSTRUCTIONS"} {
		if !strings.Contains(view, want) {
			t.Fatalf("agent settings dialog missing %q:\n%s", want, view)
		}
	}

	// Tab to Model, type a model, then save.
	for app.agentCfg.field != agentFieldModel {
		app = applyUpdate(t, app, specialKey(tea.KeyTab))
	}
	app = typeText(t, app, "opus")
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if app.agentCfg.open {
		t.Fatal("dialog stayed open after saving")
	}
	if !strings.Contains(app.toast, "Saved Claude Code settings") {
		t.Fatalf("toast = %q", app.toast)
	}
	ctx := context.Background()
	cfg, err := db.AgentSettings(ctx, "claude")
	if err != nil || cfg.Model != "opus" || !cfg.Enabled {
		t.Fatalf("saved settings = %+v, err = %v", cfg, err)
	}

	// The card now shows the configured model.
	view = ansi.Strip(app.View().Content)
	if !strings.Contains(view, "model opus") {
		t.Fatalf("agents screen doesn't show configured model:\n%s", view)
	}

	// Reopen, disable the agent, save: it shows as disabled on the screen.
	app = applyUpdate(t, app, keyPress("s", 's'))
	if !app.agentCfg.open {
		t.Fatal("reopening settings failed")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight)) // toggles Enabled -> Disabled
	if app.agentCfg.enable {
		t.Fatal("right arrow on Enabled did not disable the agent")
	}
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if cfg, _ = db.AgentSettings(ctx, "claude"); cfg.Enabled {
		t.Fatalf("agent still enabled after save: %+v", cfg)
	}
	view = ansi.Strip(app.View().Content)
	if !strings.Contains(view, "Disabled") {
		t.Fatalf("agents screen doesn't show disabled state:\n%s", view)
	}

	// Reopen and reset to defaults with ctrl+r.
	app = applyUpdate(t, app, keyPress("s", 's'))
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	app = runCmds(t, app, cmd)
	if app.agentCfg.open {
		t.Fatal("dialog stayed open after reset")
	}
	if !strings.Contains(app.toast, "Reset Claude Code settings to defaults") {
		t.Fatalf("reset toast = %q", app.toast)
	}
	if cfg, _ = db.AgentSettings(ctx, "claude"); !cfg.IsDefault() {
		t.Fatalf("settings after reset = %+v, want defaults", cfg)
	}
}

func TestAgentSettingsDialogFitsTerminalSizes(t *testing.T) {
	app, _ := newTestApp(t)
	oldInstalled := agentInstalled
	agentInstalled = func(k agent.Kind) bool { return k.ID == "claude" }
	t.Cleanup(func() { agentInstalled = oldInstalled })
	app.project = sidebarAgents
	app.focus = paneList
	for _, size := range [][2]int{{70, 20}, {80, 24}, {100, 30}, {120, 34}, {120, 45}, {160, 50}} {
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app.agentCfg = newAgentSettings(agent.Kind{ID: "claude", Name: "Claude Code", Binary: "claude"}, model.DefaultAgentSettings("claude"))
		app.sizeAgentSettings()
		modal := app.agentSettingsView()
		room := size[1] - 2 - 2*app.verticalMargin()
		if h := lipgloss.Height(modal); h > room {
			t.Fatalf("at %dx%d dialog is %d rows, room is %d:\n%s", size[0], size[1], h, room, modal)
		}
		if w := lipgloss.Width(modal); w > size[0] {
			t.Fatalf("at %dx%d dialog is %d wide", size[0], size[1], w)
		}
	}
}
