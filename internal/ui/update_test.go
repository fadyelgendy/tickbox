package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/update"
)

func TestUpdateDialog(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 100, Height: 30})
	app = applyUpdate(t, app, updateFoundMsg{&update.Release{Version: "9.0.0", Notes: "Faster"}})
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "Update available") || !strings.Contains(view, "v9.0.0") {
		t.Fatal("update dialog not shown")
	}
	// Keys go to the dialog, not the task list behind it.
	app = applyUpdate(t, app, keyPress("a", 'a'))
	if app.screen == screenForm {
		t.Fatal("a opened the task form behind the dialog")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.upd.open || app.upd.release == nil {
		t.Fatal("esc should close the dialog but keep the offer")
	}
	app = applyUpdate(t, app, keyPress("U", 'U'))
	if !app.upd.open {
		t.Fatal("U didn't reopen the dialog")
	}
	app = applyUpdate(t, app, updateInstalledMsg{})
	if !app.upd.installed || !strings.Contains(ansi.Strip(app.View().Content), "is installed") {
		t.Fatal("installed state not shown")
	}
	_, cmd := appUpdate(t, app, keyPress("r", 'r'))
	defer func() { RestartRequested = false }()
	if !RestartRequested || cmd == nil {
		t.Fatal("r didn't ask to restart")
	}
}
