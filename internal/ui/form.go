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
	formTags
	formAgent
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
	tagPick  int
	notes    textarea.Model
	field    formField
	editing  int64
	original model.Task
	// agents are the installed agents offered; agent is the chosen one's
	// index plus one, or 0 for none.
	agents []agent.Kind
	agent  int
}

func newForm() formModel {
	title := newFormInput("What needs doing?")
	title.Focus()
	due := newFormInput("today 9am")
	tags := newFormInput("#urgent space-separated…")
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
	// Tags share a row with the agent selector; see formView.
	halfWidth := max((contentWidth-2)*9/20, 14)
	f.tags.SetWidth(max(halfWidth-5, 4))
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
		if agentInstalled(kind) {
			f.agents = append(f.agents, kind)
		}
	}
	f.agent = f.pendingIndex()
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
	f.dueError = ""
	f.project = 0
	f.priority = 0
	f.agent = 0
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
	}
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
		f.agent != f.pendingIndex()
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
	}, strings.Fields(f.tags.Value()), nil
}
