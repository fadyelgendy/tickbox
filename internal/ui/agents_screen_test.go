package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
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
