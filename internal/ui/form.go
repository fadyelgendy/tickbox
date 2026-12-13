package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/dateparse"
	"github.com/fadyelgendy/tickbox/internal/model"
)

type formField int

const (
	formTitle formField = iota
	formProject
	formDue
	formPriority
	formAgent
	formTags
	formSkills
	formNotes
	formFields
)

// isChoice reports whether the field is picked with ←/→ rather than typed.
func (f formField) isChoice() bool {
	return f == formProject || f == formPriority || f == formAgent
}

type formModel struct {
	title    textinput.Model
	project  int
	due      textinput.Model
	dueError string
	priority int
	tags     textinput.Model
	// tagPick is the highlighted existing-tag suggestion.
	tagPick int
	notes   textarea.Model
	// notesPreview shows rendered Markdown inside the notes box (toggled with ctrl+p).
	notesPreview bool
	field        formField
	editing      int64
	original     model.Task
	// agents are the installed agents offered; agent is the chosen one's
	// index plus one, or 0 for none.
	agents []agent.Kind
	agent  int
	// skills are the agent skills picked for the task; skillPick picks
	// them, opened with enter on the Skills field.
	skills    []string
	skillPick skillPicker
}

func newForm() formModel {
	title := newFormInput("What needs doing?")
	title.Focus()
	due := newFormInput("today 9am")
	tags := newFormInput("#urgent #home")
	notes := newFormTextarea("Optional details, links, checklist (- [ ] item)…")
	return formModel{title: title, due: due, tags: tags, notes: notes}
}

// newFormInput returns a single-line input styled for modal forms.
func newFormInput(placeholderText string) textinput.Model {
	inputStyles := textinput.DefaultStyles(true)
	placeholder := formPlaceholderStyle()
	inputStyles.Focused = textinput.StyleState{Text: lipgloss.NewStyle().Foreground(c(colorPalette.Bright)), Placeholder: placeholder}
	inputStyles.Blurred = textinput.StyleState{Text: textStyle, Placeholder: placeholder}
	inputStyles.Cursor.Color = c(colorPalette.Accent)
	input := textinput.New()
	input.SetStyles(inputStyles)
	input.Placeholder = placeholderText
	input.Prompt = ""
	return input
}

// newFormTextarea returns a blurred multi-line input styled for modal forms.
func newFormTextarea(placeholderText string) textarea.Model {
	area := textarea.New()
	area.Prompt = ""
	styles := textarea.DefaultStyles(true)
	for _, state := range []*textarea.StyleState{&styles.Focused, &styles.Blurred} {
		state.Base = lipgloss.NewStyle()
		state.CursorLine = lipgloss.NewStyle().Foreground(c(colorPalette.Bright))
		state.Text = textStyle
		state.Placeholder = formPlaceholderStyle()
		state.EndOfBuffer = lipgloss.NewStyle()
		state.Prompt = lipgloss.NewStyle()
	}
	styles.Cursor.Color = c(colorPalette.Accent)
	area.SetStyles(styles)
	area.ShowLineNumbers = false
	area.Placeholder = placeholderText
	area.Blur()
	return area
}

func formPlaceholderStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c(blend(colorPalette.Surface, colorPalette.Muted, 0.75)))
}

func (f *formModel) setSize(width, height int) {
	// width is the outer modal width; subtract border (2) and padding (6).
	contentWidth := max(width-8, 28)
	inputWidth := clamp(contentWidth-5, 8, 80)
	f.title.SetWidth(inputWidth)
	// Tags span the full modal width; priority shares a row with agent.
	// Tags share their row with skills.
	f.tags.SetWidth(clamp(contentWidth/2-6, 6, 40))
	// The due input is resized at render time to make room for the preview.
	f.due.SetWidth(clamp(contentWidth/2-6, 6, 40))
	f.notes.SetWidth(inputWidth + 1)
	f.notes.SetHeight(layoutForHeight(height).notesH)
}

func (f *formModel) load(task model.Task, projects []model.Project) {
	f.original = task.Clone()
	f.editing = task.ID
	f.agent = 0
	f.agents = nil
	for _, kind := range agent.Kinds {
		if agentUsable(kind) {
			f.agents = append(f.agents, kind)
		}
	}
	f.agent = f.pendingIndex()
	f.skills = append([]string(nil), task.Skills...)
	f.skillPick = skillPicker{}
	f.title.SetValue(task.Title)
	f.project = projectIndexByName(projects, task.ProjectName)
	if f.project < 0 {
		f.project = 0
	}
	f.priority = int(task.Priority)
	f.dueError = ""
	if task.DueAt != nil {
		f.due.SetValue(dateparse.FormatShort(time.Now(), task.DueAt.Local()))
	} else {
		f.due.SetValue("")
	}
	names := make([]string, 0, len(task.Tags))
	for _, tag := range task.Tags {
		names = append(names, "#"+tag.Name)
	}
	f.tags.SetValue(strings.Join(names, " "))
	f.notes.SetValue(model.FormatChecklist(task.Notes, task.Subtasks))
	f.notesPreview = false
	f.focusField(formTitle)
}

func (f *formModel) loadNew(projectName string, projects []model.Project) {
	f.loadNewWithStatus(projectName, model.StatusTodo, projects)
}

func (f *formModel) loadNewWithStatus(projectName string, status model.Status, projects []model.Project) {
	if status == "" {
		status = model.StatusTodo
	}
	f.load(model.Task{ProjectName: projectName, Status: status}, projects)
	f.editing = 0
	f.title.Reset()
	f.due.Reset()
	f.tags.Reset()
	f.notes.Reset()
	f.focusField(formTitle)
}

func (f *formModel) reset() {
	f.editing = 0
	f.title.Reset()
	f.due.Reset()
	f.tags.Reset()
	f.tagPick = 0
	f.notes.Reset()
	f.notesPreview = false
	f.dueError = ""
	f.project = 0
	f.priority = 0
	f.agent = 0
	f.skills = nil
	f.skillPick = skillPicker{}
	f.focusField(formTitle)
}

// agentLocked reports why an agent can't be chosen for the task being
// edited: one is already working on it, or the task is done. New tasks are
// never locked.
func (f formModel) agentLocked() string {
	if f.editing == 0 {
		if f.original.Status == model.StatusDone {
			return "Task is done"
		}
		return ""
	}
	if run := f.original.AgentRun; run != nil && run.Status.Active() {
		return agent.Name(run.Agent) + " · " + agentStatusText(run.Status)
	}
	if f.original.Status == model.StatusDone {
		return "Task is done"
	}
	return ""
}

// pendingIndex is the selector position of the agent queued on the task
// being edited, or 0 (None).
func (f formModel) pendingIndex() int {
	for i, kind := range f.agents {
		if kind.ID == f.original.PendingAgent {
			return i + 1
		}
	}
	return 0
}

// agentKind is the agent chosen for the task, if any. It starts once the
// task is started.
func (f formModel) agentKind() (agent.Kind, bool) {
	if f.agentLocked() != "" || f.agent <= 0 || f.agent > len(f.agents) {
		return agent.Kind{}, false
	}
	return f.agents[f.agent-1], true
}

// nextField moves focus forward or back, skipping the agent field while
// it's locked.
func (f *formModel) nextField(direction int) {
	field := f.field
	for {
		field = formField((int(field) + direction + int(formFields)) % int(formFields))
		if field != formAgent || f.agentLocked() == "" {
			break
		}
	}
	f.focusField(field)
}

func (f *formModel) focusField(field formField) {
	f.field = field
	focusToggle(&f.title, field == formTitle)
	focusToggle(&f.due, field == formDue)
	focusToggle(&f.tags, field == formTags)
	if field == formNotes {
		f.notes.Focus()
	} else {
		f.notes.Blur()
		f.notesPreview = false
	}
}

// applyNotesShortcut handles Markdown formatting shortcuts while typing in
// the TUI notes editor. It reports whether the key was consumed.
func (f *formModel) applyNotesShortcut(keyStr string) bool {
	switch keyStr {
	case "alt+b":
		f.notes.InsertString("**bold**")
		return true
	case "alt+i":
		f.notes.InsertString("*italic*")
		return true
	case "alt+c":
		f.notes.InsertString("`code`")
		return true
	case "alt+k":
		f.notes.InsertString("[text](https://)")
		return true
	case "alt+h":
		f.toggleNotesLinePrefix("# ")
		return true
	case "alt+l":
		f.toggleNotesLinePrefix("- ")
		return true
	case "alt+t":
		f.toggleNotesLinePrefix("- [ ] ")
		return true
	case "alt+q":
		f.toggleNotesLinePrefix("> ")
		return true
	case "enter":
		return f.continueNotesList()
	}
	return false
}

// toggleNotesLinePrefix adds or removes a Markdown line prefix (like "# ",
// "- ", "- [ ] ", "> ") on the textarea's current line.
func (f *formModel) toggleNotesLinePrefix(prefix string) {
	lines := strings.Split(f.notes.Value(), "\n")
	row := clamp(f.notes.Line(), 0, max(len(lines)-1, 0))
	if len(lines) == 0 {
		lines = []string{""}
	}
	if strings.HasPrefix(lines[row], prefix) {
		lines[row] = strings.TrimPrefix(lines[row], prefix)
	} else {
		lines[row] = prefix + lines[row]
	}
	f.notes.SetValue(strings.Join(lines, "\n"))
	for f.notes.Line() > row {
		f.notes.CursorUp()
	}
	for f.notes.Line() < row {
		f.notes.CursorDown()
	}
	f.notes.CursorEnd()
}

// continueNotesList continues Markdown lists, checklists and blockquotes on
// Enter, or exits the list when pressing Enter on an empty item.
func (f *formModel) continueNotesList() bool {
	lines := strings.Split(f.notes.Value(), "\n")
	row := f.notes.Line()
	if row < 0 || row >= len(lines) {
		return false
	}
	line := lines[row]
	// Only auto-continue when the cursor is at the end of the line.
	if f.notes.Column() < len([]rune(line)) {
		return false
	}
	indentLen := len(line) - len(strings.TrimLeft(line, " \t"))
	indent := line[:indentLen]
	rest := line[indentLen:]

	var nextPrefix string
	var emptyItem bool
	switch {
	case strings.HasPrefix(rest, "- [ ] ") || strings.HasPrefix(rest, "- [x] ") || strings.HasPrefix(rest, "- [X] "):
		nextPrefix = indent + "- [ ] "
		emptyItem = strings.TrimSpace(rest[6:]) == ""
	case strings.HasPrefix(rest, "- ") || strings.HasPrefix(rest, "* "):
		nextPrefix = indent + rest[:2]
		emptyItem = strings.TrimSpace(rest[2:]) == ""
	case strings.HasPrefix(rest, "> "):
		nextPrefix = indent + "> "
		emptyItem = strings.TrimSpace(rest[2:]) == ""
	default:
		if num, body, ok := markdownOrdered(rest); ok {
			n := 0
			for i := 0; i < len(num)-1; i++ {
				n = n*10 + int(num[i]-'0')
			}
			sep := num[len(num)-1:]
			nextPrefix = indent + stringInt(n+1) + sep + " "
			emptyItem = strings.TrimSpace(body) == ""
		} else {
			return false
		}
	}
	if emptyItem {
		lines[row] = ""
		f.notes.SetValue(strings.Join(lines, "\n"))
		for f.notes.Line() > row {
			f.notes.CursorUp()
		}
		for f.notes.Line() < row {
			f.notes.CursorDown()
		}
		f.notes.CursorStart()
		return true
	}
	f.notes.InsertString("\n" + nextPrefix)
	return true
}

func stringInt(n int) string {
	if n <= 0 {
		return "1"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func focusToggle(input *textinput.Model, focused bool) {
	if focused {
		input.Focus()
	} else {
		input.Blur()
	}
}

func (f formModel) dirty() bool {
	return f.editing == 0 || f.title.Value() != f.original.Title || f.due.Value() != dueInput(f.original.DueAt) ||
		f.tags.Value() != tagInput(f.original.Tags) || f.notes.Value() != model.FormatChecklist(f.original.Notes, f.original.Subtasks) || int(f.original.Priority) != f.priority ||
		f.agent != f.pendingIndex() || skillsText(f.skills) != skillsText(f.original.Skills)
}

func dueInput(t *time.Time) string {
	if t == nil {
		return ""
	}
	return dateparse.FormatShort(time.Now(), t.Local())
}

func tagInput(tags []model.Tag) string {
	parts := make([]string, 0, len(tags))
	for _, tag := range tags {
		parts = append(parts, "#"+tag.Name)
	}
	return strings.Join(parts, " ")
}

func (f *formModel) task(projectID int64) (model.Task, []string, error) {
	dueAt, err := dateparse.Parse(time.Now(), f.due.Value())
	if err != nil {
		return model.Task{}, nil, err
	}
	subtasks, notes := model.ParseChecklist(f.notes.Value())
	status := f.original.Status
	if f.editing == 0 && status == "" {
		status = model.StatusTodo
	}
	return model.Task{
		ID:        f.editing,
		ProjectID: projectID,
		Title:     strings.TrimSpace(f.title.Value()),
		Notes:     notes,
		Priority:  model.Priority(f.priority),
		Status:    status,
		DueAt:     dueAt,
		Subtasks:  subtasks,
		Skills:    model.NormalizeSkills(f.skills),
	}, strings.Fields(f.tags.Value()), nil
}
