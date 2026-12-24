package ui

import (
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// Every line of a task row is exactly as wide as the list, or it would wrap
// and push the panel out of line.
func TestTaskRowsFitTheirWidth(t *testing.T) {
	now := time.Now()
	due := now.AddDate(0, 0, 40)
	tasks := []model.Task{
		{ID: 1, Title: "Tagged", Tags: []model.Tag{{Name: "errands"}}, DueAt: &due},
		{ID: 2, Title: "Offline mode for saved articles", DueAt: &due},
		{ID: 3, Title: "A long title without a tag that needs more than one line to show in full", DueAt: &due},
	}
	a := App{tasks: tasks}
	for width := 24; width <= 90; width++ {
		for _, task := range tasks {
			for _, line := range a.taskRowView(task, width, now, false) {
				if got := lipgloss.Width(line); got != width {
					t.Fatalf("%q at width %d is %d wide: %q", task.Title, width, got, line)
				}
			}
		}
	}
}

func TestFitHintsDropsWholeHints(t *testing.T) {
	line := hint([2]string{"a", "add"}, [2]string{"e", "edit"}, [2]string{"?", "help"}, [2]string{"q", "quit"})
	for width := 14; width <= lipgloss.Width(line); width++ {
		got := fitHints(line, width)
		if lipgloss.Width(got) > width {
			t.Fatalf("width %d: %q is too wide", width, got)
		}
		if !strings.Contains(got, "help") {
			t.Fatalf("width %d: %q lost help", width, got)
		}
	}
	if got := fitHints(line, 200); got != line {
		t.Fatalf("a line that fits changed: %q", got)
	}
}

func TestShortDescriptionDropsEmphasis(t *testing.T) {
	if got := shortDescription("- **Three** plans with `code`"); got != "Three plans with code" {
		t.Fatalf("shortDescription() = %q", got)
	}
}
