package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestFolderBrowserPicksSource(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"alpha", "beta/.git", ".hidden", "Gamma"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "file.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	app, db := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app = applyUpdate(t, app, keyPress("e", 'e'))
	// A path that doesn't exist yet opens at its nearest existing folder.
	app.settings.source.SetValue(filepath.Join(root, "alpha", "not-yet"))
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	b := app.settings.browser
	if !b.open || b.dir != filepath.Join(root, "alpha") {
		t.Fatalf("browser open=%v dir=%q, want %q", b.open, b.dir, filepath.Join(root, "alpha"))
	}

	// ← goes up and keeps the cursor on the folder we left.
	app = applyUpdate(t, app, specialKey(tea.KeyLeft))
	b = app.settings.browser
	names := func(b folderBrowser) []string {
		var out []string
		for _, e := range b.visible() {
			out = append(out, e.name)
		}
		return out
	}
	if b.dir != root || strings.Join(names(b), ",") != "alpha,beta,Gamma" {
		t.Fatalf("after up: dir=%q folders=%v (files and hidden folders should be left out)", b.dir, names(b))
	}
	if b.visible()[b.cursor].name != "alpha" {
		t.Fatalf("cursor on %q, want alpha", b.visible()[b.cursor].name)
	}
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "Choose source folder") || !strings.Contains(view, "beta/") || !strings.Contains(view, "git") {
		t.Fatalf("browser view:\n%s", view)
	}

	// Typing filters; a leading dot shows hidden folders.
	app = typeText(t, app, ".h")
	if got := names(app.settings.browser); strings.Join(got, ",") != ".hidden" {
		t.Fatalf("filter .h = %v", got)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape)) // clears the filter
	if !app.settings.browser.open || app.settings.browser.filter.Value() != "" {
		t.Fatal("esc with a filter should only clear it")
	}
	app = typeText(t, app, "BE")
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if app.settings.browser.dir != filepath.Join(root, "beta") {
		t.Fatalf("enter opened %q", app.settings.browser.dir)
	}
	// ctrl+s chooses the folder we're in.
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if app.settings.browser.open || !app.settings.open {
		t.Fatal("ctrl+s should close the browser and return to the dialog")
	}
	if got := app.settings.source.Value(); got != filepath.Join(root, "beta") {
		t.Fatalf("source = %q", got)
	}

	// esc in the browser goes back without changing the source.
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	app = applyUpdate(t, app, specialKey(tea.KeyLeft))
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.settings.browser.open || app.settings.source.Value() != filepath.Join(root, "beta") {
		t.Fatal("esc changed the source or left the browser open")
	}

	// Saving the dialog stores the chosen folder.
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app, _ = appUpdate(t, app, cmd())
	project, err := db.ProjectByName(context.Background(), "Inbox")
	if err != nil || project.SourcePath != filepath.Join(root, "beta") {
		t.Fatalf("saved source = %q, %v", project.SourcePath, err)
	}
}

func TestAbbreviateHomeAndStartFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.Mkdir(filepath.Join(home, "code"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := abbreviateHome(filepath.Join(home, "code")); got != "~"+string(filepath.Separator)+"code" {
		t.Errorf("abbreviateHome = %q", got)
	}
	if got := startFolder("~/code"); got != filepath.Join(home, "code") {
		t.Errorf("startFolder(~/code) = %q", got)
	}
	if got := startFolder(""); got != home {
		t.Errorf("startFolder(\"\") = %q, want home", got)
	}
	if got := truncateLeft("/very/long/path/to/project", 10); got != "…o/project" {
		t.Errorf("truncateLeft = %q", got)
	}
}
