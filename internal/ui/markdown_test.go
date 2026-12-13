package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestRenderNotesMarkdown(t *testing.T) {
	md := strings.Join([]string{
		"# Heading",
		"",
		"See **bold**, *italic*, ~~old~~, `snake_case`, and [docs](https://example.com).",
		"",
		"> quoted line",
		"",
		"- bullet item",
		"1. numbered item",
		"- [ ] open item",
		"- [x] done item",
		"",
		"```go",
		"fmt.Println(1)",
		"```",
		"---",
	}, "\n")

	rendered := renderNotes(md, 60)
	plain := ansi.Strip(rendered)
	for _, want := range []string{
		"Heading",
		"bold",
		"italic",
		"old",
		"snake_case",
		"docs",
		"│  quoted line",
		"• bullet item",
		"1. numbered item",
		"[ ] open item",
		"[x] done item",
		"fmt.Println(1)",
		"────",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("rendered markdown missing %q:\n%s", want, plain)
		}
	}
	// Raw markdown wrappers should be stripped in rendered output.
	for _, raw := range []string{"**bold**", "~~old~~", "`snake_case`", "```go"} {
		if strings.Contains(plain, raw) {
			t.Errorf("rendered markdown leaked raw syntax %q:\n%s", raw, plain)
		}
	}
}

func TestFormNotesMarkdownShortcutsAndPreview(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app.form.focusField(formNotes)

	// Heading & bold shortcuts.
	app = typeText(t, app, "Plan")
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'h', Mod: tea.ModAlt})
	if got := app.form.notes.Value(); got != "# Plan" {
		t.Fatalf("after alt+h notes = %q, want %q", got, "# Plan")
	}
	// Toggle off with alt+h again.
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'h', Mod: tea.ModAlt})
	if got := app.form.notes.Value(); got != "Plan" {
		t.Fatalf("after second alt+h notes = %q, want %q", got, "Plan")
	}

	// Smart checklist continuation on Enter, and exit on empty checklist line.
	app.form.notes.SetValue("- [ ] first")
	app.form.notes.CursorEnd()
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if got := app.form.notes.Value(); got != "- [ ] first\n- [ ] " {
		t.Fatalf("after Enter on checklist notes = %q", got)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if got := app.form.notes.Value(); got != "- [ ] first\n" {
		t.Fatalf("after Enter on empty checklist item notes = %q", got)
	}

	// Inline bold shortcut.
	app.form.notes.SetValue("Say ")
	app.form.notes.CursorEnd()
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt})
	if got := app.form.notes.Value(); got != "Say **bold**" {
		t.Fatalf("after alt+b notes = %q", got)
	}

	// Ctrl+P toggles live Markdown preview inside the Notes box.
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if !app.form.notesPreview {
		t.Fatal("ctrl+p did not enable notes preview")
	}
	view := ansi.Strip(app.formView())
	if strings.Contains(view, "**bold**") || !strings.Contains(view, "Say bold") {
		t.Fatalf("notes preview did not render markdown:\n%s", view)
	}
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
	if app.form.notesPreview {
		t.Fatal("second ctrl+p did not return to write mode")
	}
}

func TestParseChecklistIgnoresCodeFencesAndTrimsGap(t *testing.T) {
	raw := strings.Join([]string{
		"## Notes",
		"```md",
		"- [ ] example inside fence",
		"```",
		"",
		"- [ ] real subtask",
		"- [x] finished subtask",
	}, "\n")
	subs, notes := model.ParseChecklist(raw)
	if len(subs) != 2 || subs[0].Title != "real subtask" || subs[0].Done || subs[1].Title != "finished subtask" || !subs[1].Done {
		t.Fatalf("subs = %+v", subs)
	}
	if !strings.Contains(notes, "- [ ] example inside fence") {
		t.Fatalf("fenced checklist line was stripped from notes: %q", notes)
	}
	if strings.HasSuffix(notes, "\n") {
		t.Fatalf("trailing blank line not trimmed after extracting checklist: %q", notes)
	}
}
