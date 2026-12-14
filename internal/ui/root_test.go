package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/dateparse"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func appUpdate(t *testing.T, app App, msg tea.Msg) (App, tea.Cmd) {
	t.Helper()
	model, cmd := app.Update(msg)
	updated, ok := model.(App)
	if !ok {
		t.Fatalf("Update returned %T, want ui.App", model)
	}
	return updated, cmd
}

func applyUpdate(t *testing.T, app App, msg tea.Msg) App {
	t.Helper()
	model, _ := app.Update(msg)
	updated, ok := model.(App)
	if !ok {
		t.Fatalf("Update returned %T, want ui.App", model)
	}
	return updated
}

func newTestApp(t *testing.T) (App, *store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "tickbox.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// Most tests work in one project, picked in the sidebar; the app
	// itself opens on Home.
	addInbox(t, db)
	app := New(db, filepath.Join(t.TempDir(), "ui.db"))
	app.project = 0
	app = waitForTasks(t, app, 0)
	return app, db
}

// addInbox adds the project most tests use, with ID 1.
func addInbox(t *testing.T, db *store.Store) {
	t.Helper()
	if _, err := db.DB.Exec(`INSERT INTO projects(id, name, position, created_at) VALUES (1, 'Inbox', 0, '1970-01-01T00:00:00Z')`); err != nil {
		t.Fatalf("add Inbox: %v", err)
	}
}

func keyPress(text string, code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Text: text, Code: code}
}

func specialKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func runCommand(t *testing.T, command tea.Cmd) []tea.Msg {
	t.Helper()
	if command == nil {
		return nil
	}
	msg := command()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, cmd := range batch {
			if cmd != nil {
				out = append(out, runCommand(t, cmd)...)
			}
		}
		return out
	}
	if msg != nil {
		return []tea.Msg{msg}
	}
	return nil
}

func waitForTasks(t *testing.T, app App, want int) App {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, msg := range runCommand(t, loadSnapshot(app.currentFilter())) {
			if msg != nil {
				app = applyUpdate(t, app, msg)
			}
		}
		if len(app.tasks) == want {
			return app
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("loaded %d tasks, want %d", len(app.tasks), want)
	return app
}

func TestAddTaskFlow(t *testing.T) {
	app, db := newTestApp(t)
	app = waitForTasks(t, app, 0)

	app = applyUpdate(t, app, keyPress("a", 'a'))
	if app.screen != screenForm {
		t.Fatalf("screen = %v, want form", app.screen)
	}
	app.form.title.SetValue("Add flow")
	app.form.tags.SetValue("#alpha #beta")
	app.form.notes.SetValue("plain note\n- [ ] first\n- [x] second")
	model, cmd := app.saveForm()
	if cmd == nil {
		t.Fatal("saveForm returned no command")
	}
	msgs := runCommand(t, cmd)
	if len(msgs) == 0 || !isSaved(msgs[0]) {
		t.Fatalf("save messages = %#v", msgs)
	}
	model = applyUpdate(t, model, msgs[0])
	added := model
	if added.screen != screenNormal {
		t.Fatalf("screen after save = %v", added.screen)
	}
	tasks, err := db.Tasks(context.Background(), store.TaskFilter{Query: "Add flow"})
	if err != nil {
		t.Fatalf("Tasks() error = %v", err)
	}
	if len(tasks) != 1 || tasks[0].Title != "Add flow" || len(tasks[0].Tags) != 2 || len(tasks[0].Subtasks) != 2 {
		t.Fatalf("saved task = %+v", tasks)
	}
}

func isSaved(msg tea.Msg) bool {
	_, ok := msg.(savedMsg)
	return ok
}

func TestToggleDeleteAndUndo(t *testing.T) {
	app, db := newTestApp(t)
	task := model.Task{ProjectID: 1, Title: "Undo target", Status: model.StatusTodo}
	if err := db.CreateTask(context.Background(), &task, []string{"undo"}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	app = waitForTasks(t, app, 1)

	app, cmd := appUpdate(t, app, keyPress("x", 'x'))
	msgs := runCommand(t, cmd)
	if len(msgs) == 0 {
		t.Fatal("toggle returned no message")
	}
	app = applyUpdate(t, app, msgs[0])
	got, err := db.Task(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("Task() error = %v", err)
	}
	if got.Status != model.StatusDone || got.CompletedAt == nil {
		t.Fatalf("task after toggle = %+v", got)
	}

	if len(app.undoStack) != 1 {
		t.Fatalf("undo stack = %#v", app.undoStack)
	}
	app, cmd = appUpdate(t, app, keyPress("u", 'u'))
	msgs = runCommand(t, cmd)
	if len(msgs) == 0 {
		t.Fatal("undo returned no message")
	}
	app = applyUpdate(t, app, msgs[0])
	got, err = db.Task(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("Task() error = %v", err)
	}
	if got.Status != model.StatusTodo || got.CompletedAt != nil {
		t.Fatalf("task after undo = %+v", got)
	}

	app = applyUpdate(t, app, keyPress("d", 'd'))
	if app.confirmText == "" {
		t.Fatal("delete did not ask for confirmation")
	}
	app, cmd = appUpdate(t, app, keyPress("y", 'y'))
	msgs = runCommand(t, cmd)
	if len(msgs) == 0 {
		t.Fatal("delete returned no message")
	}
	app = applyUpdate(t, app, msgs[0])
	if _, err := db.Task(context.Background(), task.ID); err == nil {
		t.Fatal("task still exists after delete")
	}
	if len(app.undoStack) != 1 {
		t.Fatalf("undo stack length = %d, want 1", len(app.undoStack))
	}
	app, cmd = appUpdate(t, app, keyPress("u", 'u'))
	msgs = runCommand(t, cmd)
	if len(msgs) == 0 {
		t.Fatal("restore undo returned no message")
	}
	app = applyUpdate(t, app, msgs[0])
	got, err = db.Task(context.Background(), task.ID)
	if err != nil {
		t.Fatalf("task was not restored: %v", err)
	}
	if len(got.Tags) != 1 {
		t.Fatalf("restored tags = %+v", got.Tags)
	}
}

func TestFilterMatchesTitleNotesTags(t *testing.T) {
	app, db := newTestApp(t)
	tasks := []model.Task{
		{ProjectID: 1, Title: "Title match", Status: model.StatusTodo},
		{ProjectID: 1, Title: "Other", Notes: "contains needle note", Status: model.StatusTodo},
		{ProjectID: 1, Title: "Third", Status: model.StatusTodo},
	}
	for i := range tasks {
		if err := db.CreateTask(context.Background(), &tasks[i], []string{[]string{"alpha", "beta", "gamma"}[i]}); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 3)

	app = applyUpdate(t, app, keyPress("/", '/'))
	app.filter.SetValue("needle")
	app.query = "needle"
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	app = waitForTasks(t, app, 1) // only the notes contain "needle"
	app = waitForTasks(t, app, 1)
	if len(app.tasks) != 1 || app.tasks[0].Title != "Other" {
		t.Fatalf("notes filter result = %+v", app.tasks)
	}
}

func TestResponsiveView(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 68, Height: 24})
	_, listWidth, detailWidth, _ := app.paneGeometry()
	if detailWidth != 0 || listWidth <= 0 {
		t.Fatalf("narrow geometry sidebar/list/detail = %d/%d/%d", 0, listWidth, detailWidth)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	_, _, detailWidth, _ = app.paneGeometry()
	if detailWidth == 0 {
		t.Fatal("enter did not pin detail pane")
	}
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 30})
	_, _, detailWidth, _ = app.paneGeometry()
	if detailWidth == 0 {
		t.Fatal("wide detail pane missing")
	}
	view := app.View().Content
	if len(view) == 0 {
		t.Fatal("empty view")
	}
}

func TestFormLayoutFitsTerminal(t *testing.T) {
	sizes := [][2]int{{70, 20}, {80, 24}, {100, 28}, {100, 32}, {120, 36}}
	for _, size := range sizes {
		t.Run(string(rune('0'+size[0]/10))+"x"+string(rune('0'+size[1]/10)), func(t *testing.T) {
			app, _ := newTestApp(t)
			app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			app = applyUpdate(t, app, keyPress("a", 'a'))
			if app.screen != screenForm {
				t.Fatalf("screen = %v, want form", app.screen)
			}
			view := app.View().Content
			if got := lipgloss.Width(view); got > size[0] {
				t.Fatalf("form overlay width = %d, terminal width = %d", got, size[0])
			}
			if got := lipgloss.Height(view); got > size[1] {
				t.Fatalf("form overlay height = %d, terminal height = %d", got, size[1])
			}
			modal := app.formView()
			if got := lipgloss.Width(modal); got != app.formWidth() {
				t.Fatalf("modal width = %d, want %d", got, app.formWidth())
			}
		})
	}
}

func TestShiftTabMovesBackward(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app.form.focusField(formTags)
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if app.form.field != formAgent {
		t.Fatalf("field after shift+tab from tags = %v, want agent", app.form.field)
	}
	app = applyUpdate(t, app, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if app.form.field != formPriority {
		t.Fatalf("field after second shift+tab = %v, want priority", app.form.field)
	}
}

func TestCtrlCQuitsFromForm(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, keyPress("a", 'a'))
	_, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c in form returned no command")
	}
	if msg := cmd(); msg != tea.Quit() {
		t.Fatalf("ctrl+c command returned %#v, want tea.Quit", msg)
	}
}

func TestFormWithDuePreviewFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{70, 20}, {80, 24}, {100, 30}} {
		app, _ := newTestApp(t)
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = applyUpdate(t, app, keyPress("a", 'a'))
		app.form.due.SetValue("today 9am")
		view := app.View().Content
		if got := lipgloss.Height(view); got > size[1] {
			t.Fatalf("form height with due preview = %d, terminal height = %d", got, size[1])
		}
		if !strings.Contains(view, "Dec") && !strings.Contains(view, "Jan") {
			t.Logf("due preview view:\n%s", view)
		}
	}
}

func TestFormHeaderHasSeparatedHint(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	view := app.View().Content
	if strings.Contains(view, "New taskesc") {
		t.Fatal("modal heading and hint ran together")
	}
	if !strings.Contains(view, "esc to cancel") {
		t.Fatal("modal hint missing")
	}
}

func TestNormalLayoutFillsTerminalExactly(t *testing.T) {
	sizes := [][2]int{{68, 24}, {80, 24}, {100, 30}, {120, 34}}
	for _, size := range sizes {
		app, _ := newTestApp(t)
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := app.normalView()
		if got := lipgloss.Height(view); got != size[1] {
			t.Fatalf("normal view height at %dx%d = %d, want %d", size[0], size[1], got, size[1])
		}
		if got := lipgloss.Width(view); got != size[0] {
			t.Fatalf("normal view width at %dx%d = %d, want %d", size[0], size[1], got, size[0])
		}
	}
}

func TestSelectedTaskStaysVisible(t *testing.T) {
	app, db := newTestApp(t)
	for i := 0; i < 12; i++ {
		task := model.Task{ProjectID: 1, Title: fmt.Sprintf("Task %02d", i), Status: model.StatusTodo}
		if err := db.CreateTask(context.Background(), &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 12)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	app.selected = len(app.tasks) - 1
	_, listWidth, _, paneHeight := app.paneGeometry()
	view := ansi.Strip(app.listView(listWidth, paneHeight))
	if !strings.Contains(view, " › [ ]") {
		t.Fatal("selected cursor is outside the visible list")
	}
	if !strings.Contains(view, fmt.Sprintf("%d/%d", len(app.tasks), len(app.tasks))) {
		t.Fatal("position indicator does not show selected task")
	}
}

func TestDeleteConfirmationIsVisible(t *testing.T) {
	app, db := newTestApp(t)
	task := model.Task{ProjectID: 1, Title: "Confirm layout", Status: model.StatusTodo}
	if err := db.CreateTask(context.Background(), &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	app = applyUpdate(t, app, keyPress("d", 'd'))
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, `Delete “Confirm layout”?`) {
		t.Fatalf("view missing confirmation dialog: %s", view)
	}
	if !strings.Contains(view, "y yes  n no") {
		t.Fatalf("confirmation dialog missing key hints: %s", view)
	}
}

func TestUpcomingCountUsesUpcomingStat(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 30})
	app.stats.Upcoming = 7
	view := ansi.Strip(app.headerView())
	if !strings.Contains(view, "Upcoming 7") {
		t.Fatal("header does not use the upcoming counter")
	}
}

func TestPadRightIsANSIAware(t *testing.T) {
	styled := mutedStyle.Render("abc")
	padded := padRight(styled, 10)
	if got := lipgloss.Width(padded); got != 10 {
		t.Fatalf("styled padded width = %d, want 10", got)
	}
}

func TestFormUsesRoundedBoxesWhenSpaceAllows(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 100, Height: 32})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	if !app.formUsesBoxes() {
		t.Fatal("tall terminal did not enable boxed form fields")
	}
	view := app.formView()
	if !strings.Contains(view, "╭") || !strings.Contains(view, "╰") {
		t.Fatal("boxed form fields missing rounded borders")
	}
	if got := lipgloss.Height(view); got > 32 {
		t.Fatalf("boxed form height = %d, terminal height = 32", got)
	}
}

func TestFormUsesCompactFieldsOnSmallTerminal(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	if app.formUsesBoxes() {
		t.Fatal("small terminal used boxed form fields")
	}
	view := app.View().Content
	if got := lipgloss.Height(view); got > 24 {
		t.Fatalf("compact form height = %d, terminal height = 24", got)
	}
}

func TestHelpScreenMatchesMockupStructure(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {140, 42}} {
		app, _ := newTestApp(t)
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app.helpOpen = true
		view := app.helpScreen()
		if got := lipgloss.Width(view); got != size[0] {
			t.Fatalf("help width at %dx%d = %d, want %d", size[0], size[1], got, size[0])
		}
		if got := lipgloss.Height(view); got != size[1] {
			t.Fatalf("help height at %dx%d = %d, want %d", size[0], size[1], got, size[1])
		}
		for _, want := range []string{"Keyboard shortcuts", "NAVIGATION", "TASKS", "FILTER & SORT"} {
			if !strings.Contains(view, want) {
				t.Fatalf("help screen missing %q", want)
			}
		}
		if size[0] >= 100 {
			for _, want := range []string{"DELETE CONFIRMATION", "TOAST AFTER AN ACTION"} {
				if !strings.Contains(view, want) {
					t.Fatalf("help screen missing %q", want)
				}
			}
		}
	}
}

func TestFormKeepsStatusAndHelpVisible(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 80, Height: 24})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	view := ansi.Strip(app.formOverlay())
	if got := lipgloss.Height(view); got != 24 {
		t.Fatalf("form overlay height = %d, want 24", got)
	}
	if !strings.Contains(view, "INSERT") || !strings.Contains(view, "New task in Inbox") {
		t.Fatal("form status bar is not visible")
	}
	if !strings.Contains(view, "tab next field") {
		t.Fatal("form help line is not visible")
	}
}

func TestFormDuePreviewIsInline(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 42})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app.form.due.SetValue("fri 15:00")
	view := app.formView()
	if !strings.Contains(view, "→") {
		t.Fatal("due field missing inline parsed preview")
	}
	if strings.Count(view, "DUE") != 1 {
		t.Fatal("due field label rendered more than once")
	}
}

func TestPaintSurvivesNestedResets(t *testing.T) {
	if noColor() {
		t.Skip("colour disabled")
	}
	inner := mutedStyle.Render("a") + " " + accentStyle.Render("b")
	painted := paint(inner, colorPalette.Surface)
	seq := bgSequence(colorPalette.Surface)
	// Every reset emitted by the nested styles must be followed by the fill.
	for _, part := range strings.Split(painted, "\x1b[m")[1:] {
		if part != "" && !strings.HasPrefix(part, seq) {
			t.Fatalf("background not restored after reset: %q", painted)
		}
	}
	if got := ansi.Strip(painted); got != "a b" {
		t.Fatalf("paint changed text: %q", got)
	}
}

// settle reloads snapshots until the app stops asking for another one,
// mirroring how project changes select their target project.
func settle(t *testing.T, app App) App {
	t.Helper()
	cmd := loadSnapshot(app.currentFilter())
	for i := 0; cmd != nil && i < 5; i++ {
		app, cmd = appUpdate(t, app, cmd())
	}
	return app
}

func typeText(t *testing.T, app App, text string) App {
	t.Helper()
	for _, r := range text {
		app = applyUpdate(t, app, keyPress(string(r), r))
	}
	return app
}

func TestSidebarProjectManagement(t *testing.T) {
	app, db := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, specialKey(tea.KeyTab)) // list -> sidebar
	if app.focus != paneSidebar {
		t.Fatalf("focus = %v, want sidebar", app.focus)
	}

	// Create: n opens the new project dialog, with the agent settings in
	// it; typing "q" must not quit while it's open.
	app = applyUpdate(t, app, keyPress("n", 'n'))
	if !app.settings.open || !app.settings.creating || app.settings.field != settingsName {
		t.Fatal("n did not open the new project dialog")
	}
	app = typeText(t, app, "Quarterly")
	if got := app.settings.nameInput.Value(); got != "Quarterly" {
		t.Fatalf("name = %q, want Quarterly", got)
	}
	view := ansi.Strip(app.View().Content)
	if !strings.Contains(view, "New project") || !strings.Contains(view, "SOURCE LOCATION") || !strings.Contains(view, "AGENT RULES") {
		t.Fatal("new project dialog doesn't show the agent settings")
	}
	dir := t.TempDir()
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // name -> source
	app = typeText(t, app, dir)
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // source -> access
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // access -> session
	app = applyUpdate(t, app, specialKey(tea.KeyEnter)) // session -> rules
	app = typeText(t, app, "Run tests")
	app, cmd := appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	if app.settings.open {
		t.Fatalf("dialog still open: %q", app.settings.errorText)
	}
	project, _ := app.selectedProject()
	if project.Name != "Quarterly" {
		t.Fatalf("selected project = %q, want new project selected", project.Name)
	}
	if project.SourcePath != dir || project.AgentRules != "Run tests" || project.AgentAccess != model.AccessGuarded || project.AgentSession != model.SessionSeparate {
		t.Fatalf("new project settings = %q %q %q %q", project.SourcePath, project.AgentRules, project.AgentAccess, project.AgentSession)
	}

	// A duplicate name is refused in the dialog.
	app = applyUpdate(t, app, keyPress("n", 'n'))
	app = typeText(t, app, "quarterly")
	app, cmd = appUpdate(t, app, tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	if cmd != nil || !strings.Contains(app.settings.errorText, "already exists") {
		t.Fatalf("duplicate name not refused: %q", app.settings.errorText)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	app = applyUpdate(t, app, keyPress("y", 'y'))
	if app.settings.open {
		t.Fatal("esc, y didn't close the dialog")
	}

	// Rename.
	app = applyUpdate(t, app, keyPress("r", 'r'))
	for range "Quarterly" {
		app = applyUpdate(t, app, specialKey(tea.KeyBackspace))
	}
	app = typeText(t, app, "Q1 plans")
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	project, _ = app.selectedProject()
	if project.Name != "Q1 plans" {
		t.Fatalf("renamed project = %q, want Q1 plans", project.Name)
	}

	// Delete removes the project with its tasks, and goes back to Home.
	task := model.Task{ProjectID: project.ID, Title: "Keep me", Status: model.StatusTodo}
	if err := db.CreateTask(context.Background(), &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	app = applyUpdate(t, app, keyPress("d", 'd'))
	if app.confirmProjectID != project.ID {
		t.Fatal("d in sidebar did not ask to delete the project")
	}
	app, cmd = appUpdate(t, app, keyPress("y", 'y'))
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	if len(app.projects) != 1 {
		t.Fatalf("projects after delete = %d, want 1", len(app.projects))
	}
	if !app.isHome() || len(app.tasks) != 0 {
		t.Fatalf("after delete project = %d with %d tasks, want Home with none", app.project, len(app.tasks))
	}
	if _, err := db.Task(context.Background(), task.ID); err == nil {
		t.Fatal("the deleted project's task is still there")
	}

	// Home isn't a project: it can't be deleted or renamed.
	app = applyUpdate(t, app, keyPress("d", 'd'))
	if app.confirmText != "" || app.errorText == "" {
		t.Fatal("deleting Home was not refused")
	}
	app = applyUpdate(t, app, keyPress("r", 'r'))
	if app.projectEdit != projectEditNone {
		t.Fatal("renaming Home was not refused")
	}
}

func TestProjectPickerMovesTask(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for _, name := range []string{"Work", "Personal", "Side project"} {
		if _, err := db.CreateProject(ctx, name); err != nil {
			t.Fatalf("CreateProject(%q) error = %v", name, err)
		}
	}
	task := model.Task{ProjectID: 1, Title: "Pick me", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})

	// esc cancels without moving.
	app = applyUpdate(t, app, keyPress("m", 'm'))
	if !app.picker.open {
		t.Fatal("m did not open the project picker")
	}
	if got := app.pickerMatches()[app.picker.cursor].Name; got == "Inbox" {
		t.Fatal("picker started on the task's current project")
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.picker.open {
		t.Fatal("esc did not close the picker")
	}

	// Fuzzy filter then enter moves the task.
	app = applyUpdate(t, app, keyPress("m", 'm'))
	app = typeText(t, app, "sdp")
	matches := app.pickerMatches()
	if len(matches) != 1 || matches[0].Name != "Side project" {
		t.Fatalf("filter sdp matched %+v, want Side project", matches)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "Move to project") {
		t.Fatal("picker modal not rendered")
	}
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	if app.picker.open || cmd == nil {
		t.Fatal("enter did not close the picker and move the task")
	}
	app, _ = appUpdate(t, app, cmd())
	moved, err := db.Task(ctx, task.ID)
	if err != nil {
		t.Fatalf("Task() error = %v", err)
	}
	if moved.ProjectName != "Side project" {
		t.Fatalf("task project = %q, want Side project", moved.ProjectName)
	}
	if len(app.undoStack) != 1 || app.undoStack[0].Kind != "move" {
		t.Fatal("move was not added to the undo stack")
	}
}

func TestProjectPickerFitsSmallTerminals(t *testing.T) {
	for _, size := range [][2]int{{70, 20}, {80, 24}, {140, 42}} {
		app, db := newTestApp(t)
		for i := 0; i < 15; i++ {
			if _, err := db.CreateProject(context.Background(), fmt.Sprintf("Project %02d", i)); err != nil {
				t.Fatalf("CreateProject() error = %v", err)
			}
		}
		task := model.Task{ProjectID: 1, Title: "Fit", Status: model.StatusTodo}
		if err := db.CreateTask(context.Background(), &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
		app = waitForTasks(t, app, 1)
		app = applyUpdate(t, app, tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		app = applyUpdate(t, app, keyPress("m", 'm'))
		view := app.View().Content
		if got := lipgloss.Height(view); got != size[1] {
			t.Fatalf("picker view height at %v = %d", size, got)
		}
		if got := lipgloss.Width(view); got > size[0] {
			t.Fatalf("picker view width at %v = %d", size, got)
		}
		if !strings.Contains(ansi.Strip(view), "esc to cancel") || !strings.Contains(ansi.Strip(view), "/16") {
			t.Fatalf("picker header or position missing at %v", size)
		}
	}
}

func TestSidebarTagManagement(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for _, spec := range []struct {
		title string
		tags  []string
	}{{"One", []string{"#alpha", "#beta"}}, {"Two", []string{"#alpha"}}} {
		task := model.Task{ProjectID: 1, Title: spec.title, Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, spec.tags); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, specialKey(tea.KeyTab)) // focus sidebar

	// Tags start hidden, so the cursor cannot reach them.
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	if _, ok := app.sidebarTagSelected(); ok {
		t.Fatal("cursor reached a hidden tag")
	}
	app = applyUpdate(t, app, keyPress("T", 'T'))

	// Only Inbox exists, so one step down lands on the first tag.
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	if tag, ok := app.sidebarTagSelected(); !ok || tag.Name != "alpha" {
		t.Fatalf("cursor on %+v, want #alpha", tag)
	}

	// enter toggles the tag filter.
	app, cmd := appUpdate(t, app, specialKey(tea.KeyEnter))
	app, _ = appUpdate(t, app, cmd())
	if app.tagFilter != "alpha" || len(app.tasks) != 2 {
		t.Fatalf("filter = %q with %d tasks, want alpha with 2", app.tagFilter, len(app.tasks))
	}

	// Rename keeps the active filter pointing at the tag.
	app = applyUpdate(t, app, keyPress("r", 'r'))
	for range "alpha" {
		app = applyUpdate(t, app, specialKey(tea.KeyBackspace))
	}
	app = typeText(t, app, "gamma")
	app, cmd = appUpdate(t, app, specialKey(tea.KeyEnter))
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	if app.tagFilter != "gamma" {
		t.Fatalf("filter after rename = %q, want gamma", app.tagFilter)
	}

	// Delete removes it from tasks and clears the filter.
	app = applyUpdate(t, app, keyPress("d", 'd'))
	if app.confirmTagID == 0 {
		t.Fatal("d on a tag did not ask for confirmation")
	}
	app, cmd = appUpdate(t, app, keyPress("y", 'y'))
	app, _ = appUpdate(t, app, cmd())
	app = settle(t, app)
	if app.tagFilter != "" || len(app.tasks) != 2 {
		t.Fatalf("after delete filter = %q with %d tasks, want no filter and 2 tasks", app.tagFilter, len(app.tasks))
	}
	if len(app.tags) != 1 || app.tags[0].Name != "beta" {
		t.Fatalf("tags after delete = %+v, want only beta", app.tags)
	}
	if app.sidebarTag != 0 {
		t.Fatalf("cursor = %d, want clamped onto remaining tag", app.sidebarTag)
	}

	// Moving up from the first tag returns to the projects.
	app = applyUpdate(t, app, specialKey(tea.KeyUp))
	if app.sidebarTag != -1 {
		t.Fatal("up from the first tag did not return to projects")
	}

	// T hides the tags again and moves the cursor off them.
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, keyPress("T", 'T'))
	if app.showTags || app.sidebarTag != -1 {
		t.Fatalf("after hiding showTags=%v cursor=%d", app.showTags, app.sidebarTag)
	}
}

func TestTagFilterSearchesAllProjects(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	work, err := db.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	for _, projectID := range []int64{1, work.ID} {
		task := model.Task{ProjectID: projectID, Title: "Shared", Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, []string{"#shared"}); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 1) // Inbox only
	app.tagFilter = "shared"
	app = waitForTasks(t, app, 2)
	app.tagFilter = ""
	app = waitForTasks(t, app, 1)
}

func TestProjectMarkerDimsDuringTagFilter(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	if !strings.Contains(ansi.Strip(app.sidebarView(30, 20)), "● Inbox") {
		t.Fatal("active project marker missing without a tag filter")
	}
	app.tagFilter = "anything"
	sidebar := app.sidebarView(30, 20)
	if !strings.Contains(ansi.Strip(sidebar), "○ Inbox") {
		t.Fatal("project marker not dimmed while a tag filter is active")
	}
	if strings.Contains(sidebar, accentStyle.Bold(true).Render("○ Inbox")) {
		t.Fatal("dimmed project marker still uses the accent style")
	}
}

func TestDueCalendarPopup(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	app.form.focusField(formDue)
	app.form.due.SetValue("2026-12-11 15:00")

	// enter on Due opens the calendar at the typed date.
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if !app.calendar.open {
		t.Fatal("enter on Due did not open the calendar")
	}
	if got := app.calendar.value().Format("2006-01-02 15:04"); got != "2026-12-11 15:00" {
		t.Fatalf("calendar opened at %s, want the typed date", got)
	}
	if !strings.Contains(ansi.Strip(app.View().Content), "December 2026") {
		t.Fatal("calendar not rendered")
	}

	// esc leaves the typed value alone.
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.calendar.open || app.screen != screenForm || app.form.due.Value() != "2026-12-11 15:00" {
		t.Fatal("esc should only close the calendar")
	}

	// Pick: +1 day, +1 week, next month, hour +1, minute +5.
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	app = applyUpdate(t, app, specialKey(tea.KeyRight))
	app = applyUpdate(t, app, specialKey(tea.KeyDown))
	app = applyUpdate(t, app, keyPress("]", ']'))
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app = applyUpdate(t, app, specialKey(tea.KeyUp))
	app = applyUpdate(t, app, specialKey(tea.KeyTab))
	app = applyUpdate(t, app, specialKey(tea.KeyUp))
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	if app.calendar.open {
		t.Fatal("enter did not close the calendar")
	}
	parsed, err := dateparse.Parse(time.Now(), app.form.due.Value())
	if err != nil || parsed == nil {
		t.Fatalf("calendar wrote unparseable due %q: %v", app.form.due.Value(), err)
	}
	if got := parsed.Format("2006-01-02 15:04"); got != "2027-01-19 16:05" {
		t.Fatalf("picked %s, want 2027-01-19 16:05", got)
	}

	// Backspace clears the due date.
	app = applyUpdate(t, app, specialKey(tea.KeyEnter))
	app = applyUpdate(t, app, specialKey(tea.KeyBackspace))
	if app.calendar.open || app.form.due.Value() != "" {
		t.Fatal("backspace in the calendar did not clear the due date")
	}

	// Typing natural language still works.
	app = typeText(t, app, "tomorrow 9am")
	if app.form.due.Value() != "tomorrow 9am" || app.form.dueError != "" {
		t.Fatalf("typed due = %q (error %q)", app.form.due.Value(), app.form.dueError)
	}
}

func TestAddMonthsClampsDay(t *testing.T) {
	jan31 := time.Date(2027, time.January, 31, 0, 0, 0, 0, time.UTC)
	if got := addMonths(jan31, 1); got.Month() != time.February || got.Day() != 28 {
		t.Fatalf("Jan 31 + 1 month = %v, want Feb 28", got)
	}
	if got := addMonths(jan31, -2); got.Month() != time.November || got.Day() != 30 {
		t.Fatalf("Jan 31 - 2 months = %v, want Nov 30", got)
	}
}

func TestFormTextFieldsAcceptHAndL(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	app = applyUpdate(t, app, keyPress("a", 'a'))
	for _, field := range []formField{formTitle, formTags, formNotes, formDue} {
		app.form.focusField(field)
		app = typeText(t, app, "hello")
	}
	for name, got := range map[string]string{
		"title": app.form.title.Value(),
		"tags":  app.form.tags.Value(),
		"notes": app.form.notes.Value(),
		"due":   app.form.due.Value(),
	} {
		if got != "hello" {
			t.Fatalf("%s = %q, want hello", name, got)
		}
	}

	// ← moves the cursor in a text field instead of being swallowed.
	app.form.focusField(formTitle)
	app = applyUpdate(t, app, specialKey(tea.KeyLeft))
	app = typeText(t, app, "X")
	if got := app.form.title.Value(); got != "hellXo" {
		t.Fatalf("title after ← and typing = %q, want hellXo", got)
	}

	// h/l still change options on choice fields.
	app.form.focusField(formPriority)
	app = applyUpdate(t, app, keyPress("l", 'l'))
	if app.form.priority != 1 {
		t.Fatalf("priority after l = %d, want 1", app.form.priority)
	}
}

func TestTimerStartStopAndDisplay(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "Timed task", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	app = waitForTasks(t, app, 1)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 40})

	app, cmd := appUpdate(t, app, keyPress("s", 's'))
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	running, err := db.RunningEntries(ctx)
	if err != nil || len(running) != 1 || running[0].TaskID != task.ID {
		t.Fatalf("RunningEntries() = %+v, %v", running, err)
	}
	app = waitForTasks(t, app, 1)
	if len(app.running) != 1 || !app.timerTicking {
		t.Fatalf("app did not pick up the running timer: running=%v ticking=%v", app.running, app.timerTicking)
	}
	if got := app.tasks[0]; got.Status != model.StatusInProgress {
		t.Fatalf("status after start = %s, want in_progress", got.Status)
	}
	view := ansi.Strip(app.View().Content)
	for _, want := range []string{"TIME TRACKED", "▶ 0:00:0", "Timed task"} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}

	app, cmd = appUpdate(t, app, keyPress("s", 's'))
	for _, msg := range runCommand(t, cmd) {
		app = applyUpdate(t, app, msg)
	}
	if running, _ := db.RunningEntries(ctx); len(running) != 0 {
		t.Fatalf("timer still running after second s: %+v", running)
	}
	app = waitForTasks(t, app, 1)
	if len(app.running) != 0 {
		t.Fatal("app still shows a running timer")
	}
	// The tick loop winds down once nothing is running.
	app = applyUpdate(t, app, timerTickMsg{})
	if app.timerTicking {
		t.Fatal("timer tick loop kept going with nothing running")
	}
	if entries, _ := db.TimeEntries(ctx, task.ID); len(entries) != 1 || entries[0].EndedAt == nil {
		t.Fatalf("stored entries = %+v", entries)
	}
}

func TestSortMovedToO(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, keyPress("o", 'o'))
	if app.sort != store.SortPriority {
		t.Fatalf("sort after o = %s, want priority", app.sort)
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[time.Duration]string{
		0:                               "0m",
		45 * time.Second:                "45s",
		12*time.Minute + 30*time.Second: "12m",
		time.Hour + 5*time.Minute:       "1h 05m",
		26*time.Hour + 59*time.Minute:   "26h 59m",
	}
	for d, want := range cases {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", d, got, want)
		}
	}
	if got := formatClock(time.Hour + 2*time.Minute + 3*time.Second); got != "1:02:03" {
		t.Errorf("formatClock = %q", got)
	}
}

func TestTimeReportView(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	short := model.Task{ProjectID: 1, Title: "Short task", Status: model.StatusTodo}
	long := model.Task{ProjectID: 1, Title: "Long task", Status: model.StatusTodo}
	untimed := model.Task{ProjectID: 1, Title: "Never timed", Status: model.StatusTodo}
	for _, task := range []*model.Task{&short, &long, &untimed} {
		if err := db.CreateTask(ctx, task, nil); err != nil {
			t.Fatal(err)
		}
	}
	end := time.Now().UTC().Truncate(time.Second)
	for _, e := range []struct {
		id  int64
		dur time.Duration
	}{{short.ID, 10 * time.Minute}, {long.ID, 90 * time.Minute}} {
		if _, err := db.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?,?,?)`,
			e.id, end.Add(-e.dur).Format(time.RFC3339), end.Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
	}
	app = waitForTasks(t, app, 3)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 30})

	app, cmd := appUpdate(t, app, keyPress("t", 't'))
	if !app.report.open {
		t.Fatal("t did not open the report")
	}
	app.report.period = periodAll
	for _, msg := range runCommand(t, loadReport(periodAll)) {
		app = applyUpdate(t, app, msg)
	}
	_ = cmd
	view := ansi.Strip(app.View().Content)
	longAt, shortAt := strings.Index(view, "Long task"), strings.Index(view, "Short task")
	if longAt < 0 || shortAt < 0 || longAt > shortAt {
		t.Fatalf("report should list Long task before Short task:\n%s", view)
	}
	for _, want := range []string{"Time report", "1h 30m", "10m", "2 tasks", "1h 40m", "REPORT"} {
		if !strings.Contains(view, want) {
			t.Fatalf("report missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Never timed") {
		t.Fatal("untimed task should not be listed")
	}

	// → cycles the period and reloads.
	app, cmd = appUpdate(t, app, specialKey(tea.KeyRight))
	if app.report.period != periodToday || cmd == nil {
		t.Fatalf("period after → = %v", app.report.period)
	}
	app = applyUpdate(t, app, specialKey(tea.KeyEscape))
	if app.report.open {
		t.Fatal("esc did not close the report")
	}
}

func TestReportPeriodSince(t *testing.T) {
	// Sunday 6 Dec 2026, 15:00: the week began Monday 30 Nov.
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.Local)
	if got := periodWeek.since(now); !got.Equal(time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("week since = %v", got)
	}
	if got := periodToday.since(now); !got.Equal(time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("today since = %v", got)
	}
	if !periodAll.since(now).IsZero() {
		t.Fatal("all time should have zero since")
	}
}

func TestTimersRunInParallel(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for _, title := range []string{"First task", "Second task"} {
		task := model.Task{ProjectID: 1, Title: title, Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 140, Height: 40})

	start := func(app App) App {
		app, cmd := appUpdate(t, app, keyPress("s", 's'))
		for _, msg := range runCommand(t, cmd) {
			app = applyUpdate(t, app, msg)
		}
		return waitForTasks(t, app, 2)
	}
	app = start(app)
	app = applyUpdate(t, app, keyPress("j", 'j'))
	app = start(app)

	running, err := db.RunningEntries(ctx)
	if err != nil || len(running) != 2 {
		t.Fatalf("RunningEntries() = %+v, %v; want both tasks running", running, err)
	}
	if len(app.running) != 2 {
		t.Fatalf("app shows %d running timers, want 2", len(app.running))
	}
	app.toast = "" // the status line shows timers once the toast expires
	if view := ansi.Strip(app.View().Content); !strings.Contains(view, "+1 running") {
		t.Fatalf("status bar doesn't mention the other timer:\n%s", view)
	}
}

func TestSoundWhenTaskIsDone(t *testing.T) {
	plays := 0
	var notes []string
	SoundAlerts, playSound = true, func() bool { plays++; return true }
	Notifications, sendNotification = true, func(title, body string) bool { notes = append(notes, title+": "+body); return true }
	t.Cleanup(func() {
		SoundAlerts, playSound = false, alert.Play
		Notifications, sendNotification = false, alert.Notify
	})

	app, db := newTestApp(t)
	ctx := context.Background()
	task := model.Task{ProjectID: 1, Title: "Ring me", Status: model.StatusTodo}
	if err := db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	reload := func(app App) App {
		for _, msg := range runCommand(t, loadSnapshot(app.currentFilter())) {
			var cmd tea.Cmd
			app, cmd = appUpdate(t, app, msg)
			runCommand(t, cmd)
		}
		return app
	}
	app = reload(app)
	if plays != 0 {
		t.Fatalf("rang %d times on start", plays)
	}
	// Done by another process, such as an agent through the MCP server.
	if err := db.SetStatus(ctx, task.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	app = reload(app)
	if plays != 1 {
		t.Fatalf("rang %d times after the task was done, want 1", plays)
	}
	if len(notes) != 1 || notes[0] != "Task done: Ring me" {
		t.Fatalf("notifications after the task was done = %q", notes)
	}
	reload(app)
	if plays != 1 || len(notes) != 1 {
		t.Fatalf("rang again with nothing new: %d sounds, %d notifications", plays, len(notes))
	}

	// Without a sound player, the terminal bell rings instead.
	playSound = func() bool { return false }
	if msg, ok := playAlert().(tea.RawMsg); !ok || msg.Msg != "\a" {
		t.Fatalf("playAlert() without a player = %#v, want the bell", msg)
	}
}

func TestSidebarSectionSeparators(t *testing.T) {
	app, _ := newTestApp(t)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	sidebarWidth, _, _, paneHeight := app.paneGeometry()
	innerWidth := sidebarWidth - 4
	sep := strings.Repeat("─", innerWidth)

	check := func(label string, view string) {
		t.Helper()
		homeAt := strings.Index(view, "⌂ Home")
		agentsAt := strings.Index(view, "◈ Agents")
		projAt := strings.Index(view, "PROJECTS")
		tagsAt := strings.Index(view, "TAGS")
		if homeAt < 0 || agentsAt < 0 || projAt < 0 || tagsAt < 0 {
			t.Fatalf("%s: missing sidebar headings:\n%s", label, view)
		}
		if agentsAt <= homeAt || agentsAt >= projAt {
			t.Fatalf("%s: Agents should sit between Home and PROJECTS:\n%s", label, view)
		}
		if !strings.Contains(view[agentsAt:projAt], sep) {
			t.Fatalf("%s: missing separator between Home and PROJECTS:\n%s", label, view)
		}
		if !strings.Contains(view[projAt:tagsAt], sep) {
			t.Fatalf("%s: missing separator between PROJECTS and TAGS:\n%s", label, view)
		}
	}

	check("collapsed tags", ansi.Strip(app.sidebarView(sidebarWidth, paneHeight)))
	app.showTags = true
	check("expanded tags", ansi.Strip(app.sidebarView(sidebarWidth, paneHeight)))
}

func TestTaskListRowBorders(t *testing.T) {
	app, db := newTestApp(t)
	ctx := context.Background()
	for _, title := range []string{"First row", "Second row"} {
		task := model.Task{ProjectID: 1, Title: title, Status: model.StatusTodo}
		if err := db.CreateTask(ctx, &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	app = waitForTasks(t, app, 2)
	app = applyUpdate(t, app, tea.WindowSizeMsg{Width: 120, Height: 34})
	_, listWidth, _, paneHeight := app.paneGeometry()
	view := ansi.Strip(app.listView(listWidth, paneHeight))
	sep := strings.Repeat("─", listWidth-4)
	firstAt := strings.Index(view, "First row")
	secondAt := strings.Index(view, "Second row")
	if firstAt < 0 || secondAt < 0 {
		t.Fatalf("tasks missing or out of order:\n%s", view)
	}
	lo, hi := min(firstAt, secondAt), max(firstAt, secondAt)
	if !strings.Contains(view[lo:hi], sep) {
		t.Fatalf("missing row border between tasks:\n%s", view)
	}
}
