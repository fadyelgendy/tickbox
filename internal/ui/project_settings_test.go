package ui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestProjectAgentSettingsDialog(t *testing.T) {
	app, db := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, specialKey(tea.KeyTab)) // list -> sidebar (Inbox)

	app = applyUpdate(t, app, keyPress("e", 'e'))
	if !app.settings.open || app.screen == screenForm {
		t.Fatal("e in the sidebar did not open the agent settings dialog")
	}
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "Agent settings") || !strings.Contains(view, "SOURCE LOCATION") {
		t.Fatal("dialog is not drawn")
	}

	// A folder that doesn't exist is refused and the dialog stays open.
	app = typeText(t, app, filepath.Join(t.TempDir(), "nope"))
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || !app.settings.open || !strings.Contains(app.settings.errorText, "doesn't exist") {
		t.Fatalf("bad source not refused: open=%v err=%q", app.settings.open, app.settings.errorText)
	}

	// esc on a changed dialog asks first; n keeps editing.
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if !app.settings.confirming {
		t.Fatal("esc with changes did not ask to discard")
	}
	app = applyUpdate(t, app, keyPress("n", 'n'))
	if !app.settings.open || app.settings.confirming {
		t.Fatal("n did not return to the dialog")
	}

	dir := t.TempDir()
	app.settings.source.SetValue("")
	app = typeText(t, app, dir)
	// Full access is the default, with a warning.
	if app.settings.access != model.AccessFull || !strings.Contains(ansi.Strip(app.View().Content), "No prompts or sandbox: agents can run any command") {
		t.Fatal("settings don't default to full access with a warning")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // enter moves to access
	if app.settings.field != settingsAccess {
		t.Fatal("enter on source did not move to the access field")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if app.settings.access != model.AccessGuarded || !strings.Contains(ansi.Strip(app.View().Content), "risky actions are blocked") {
		t.Fatal("→ did not switch to guarded")
	}
	// Separate session is the default, with descriptions of both modes visible.
	view := ansi.Strip(app.View().Content)
	if app.settings.session != model.SessionSeparate || !strings.Contains(view, "AGENT SESSION") ||
		!strings.Contains(view, "Separate session (default)") ||
		!strings.Contains(view, "avoids context poisoning") ||
		!strings.Contains(view, "shares one session") {
		t.Fatalf("settings don't default to separate session with both descriptions:\n%s", view)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // enter moves to session
	if app.settings.field != settingsSession {
		t.Fatal("enter on access did not move to the session field")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if app.settings.session != model.SessionSame {
		t.Fatal("→ did not switch to same session")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // and on to rules
	if app.settings.field != settingsRules {
		t.Fatal("enter on session did not move to the rules field")
	}
	app = typeText(t, app, "Run the tests")
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // newline in rules
	app = applyUpdate(t, app, tea.PasteMsg{Content: "Never push to main"})
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	if app.settings.open {
		t.Fatalf("dialog still open after save: %q", app.settings.errorText)
	}
	project, err := db.ProjectByName(context.Background(), "Inbox")
	if err != nil {
		t.Fatal(err)
	}
	if project.SourcePath != dir || project.AgentRules != "Run the tests\nNever push to main" || project.AgentAccess != model.AccessGuarded || project.AgentSession != model.SessionSame {
		t.Fatalf("saved project = %+v", project)
	}

	// Reopening shows the saved values; esc without changes just closes.
	app = applyUpdate(t, app, keyPress("e", 'e'))
	if app.settings.source.Value() != dir || app.settings.session != model.SessionSame || !strings.Contains(app.settings.rules.Value(), "Never push") {
		t.Fatal("dialog did not load the saved settings")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.settings.open {
		t.Fatal("esc without changes did not close the dialog")
	}
}

func TestProjectAgentSettingsDialogFitsTerminals(t *testing.T) {
	app, _ := newTestApp(t)
	for _, creating := range []bool{false, true} {
		for _, size := range [][2]int{{100, 30}, {120, 34}, {160, 45}} {
			app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			if creating {
				app = applyUpdate(t, app, keyPress("n", 'n'))
			} else {
				app.focus = paneSidebar
				app = applyUpdate(t, app, keyPress("e", 'e'))
			}
			view := ansi.Strip(app.View().Content)
			lines := strings.Split(view, "\n")
			if len(lines) != size[1] {
				t.Fatalf("creating=%v at %v: got %d lines, want %d", creating, size, len(lines), size[1])
			}
			for _, want := range []string{"AGENT SESSION", "Separate session (default)", "Same session", "avoids context poisoning", "shares one session"} {
				if !strings.Contains(view, want) {
					t.Fatalf("creating=%v at %v missing %q:\n%s", creating, size, want, view)
				}
			}
			app = applyUpdate(t, app, specialKey(tea.KeyEscape))
		}
	}
}
