package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestTagFieldSuggestsExistingTags(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app.tags = []model.Tag{{ID: 1, Name: "work"}, {ID: 2, Name: "home"}, {ID: 3, Name: "writing"}}
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app.form.focusField(formTags)

	if got := len(app.tagSuggestions()); got != 3 {
		t.Fatalf("suggestions on empty field = %d, want 3", got)
	}
	if view := ansi.Strip(app.formView()); !strings.Contains(view, "#home") {
		t.Fatalf("form view does not show suggestions:\n%s", view)
	}

	// Typing narrows the list; ↓ picks the next match and enter adds it.
	app = typeText(t, app, "#w")
	if got := len(app.tagSuggestions()); got != 2 {
		t.Fatalf("suggestions for #w = %d, want 2", got)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if got := app.form.tags.Value(); got != "#writing " {
		t.Fatalf("tags after picking = %q, want %q", got, "#writing ")
	}

	// Tags already in the field aren't offered again; → accepts at the end.
	for _, tag := range app.tagSuggestions() {
		if tag.Name == "writing" {
			t.Fatal("writing is suggested twice")
		}
	}
	app = typeText(t, app, "h")
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	if got := app.form.tags.Value(); got != "#writing #home " {
		t.Fatalf("tags after → = %q, want %q", got, "#writing #home ")
	}

	// New tags can still be typed freely.
	app = typeText(t, app, "#brandnew")
	if got := app.form.tags.Value(); got != "#writing #home #brandnew" {
		t.Fatalf("tags = %q", got)
	}
}
