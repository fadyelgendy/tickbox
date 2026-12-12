package ui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/store"
)

// homeApp is a test app on Home, with the sample tasks.
func homeApp(t *testing.T, width, height int) App {
	t.Helper()
	app, db := newTestApp(t)
	if err := store.Seed(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	app.project = sidebarHome
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: width, Height: height})
	for _, msg := range runCommand(t, loadSnapshot(app.currentFilter())) {
		app = applyUpdate(t, app, msg)
	}
	return app
}

func TestHomeHasNoSidebarsAndFillsTerminal(t *testing.T) {
	for _, size := range [][2]int{{68, 24}, {80, 24}, {100, 30}, {120, 40}, {200, 50}} {
		app := homeApp(t, size[0], size[1])
		sidebar, list, detail, _ := app.paneGeometry()
		if sidebar != 0 || detail != 0 {
			t.Fatalf("at %v Home shows a sidebar (%d) or detail (%d)", size, sidebar, detail)
		}
		if list != app.contentWidth() {
			t.Fatalf("at %v Home is %d wide, want %d", size, list, app.contentWidth())
		}
		view := app.normalView()
		if got := lipgloss.Height(view); got != size[1] {
			t.Fatalf("height at %v = %d", size, got)
		}
		if got := lipgloss.Width(view); got != size[0] {
			t.Fatalf("width at %v = %d", size, got)
		}
		if os.Getenv("TICKBOX_SHOW_HOME") != "" {
			t.Logf("%v\n%s", size, ansi.Strip(view))
		}
	}
}

func TestHomeChartsShowWhenTall(t *testing.T) {
	app := homeApp(t, 160, 50)
	if len(app.charts.Days) != store.ChartDays {
		t.Fatalf("charts not loaded on Home: %+v", app.charts)
	}
	view := ansi.Strip(app.normalView())
	for _, want := range []string{"DONE · 14 DAYS", "TRACKED · 14 DAYS", "OPEN BY PROJECT", "OPEN BY PRIORITY"} {
		if !strings.Contains(view, want) {
			t.Errorf("Home is missing %q", want)
		}
	}
}

func TestHomeTabShowsSidebar(t *testing.T) {
	app := homeApp(t, 140, 40)
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	if sidebar, _, _, _ := app.paneGeometry(); sidebar == 0 {
		t.Fatal("tab on Home doesn't show the sidebar")
	}
}
