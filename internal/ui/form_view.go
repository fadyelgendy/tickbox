package ui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/dateparse"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func (a App) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	keyMsg, isKey := msg.(tea.KeyPressMsg)
	if !isKey {
		return a, nil
	}
	if keyMsg.String() == "ctrl+c" {
		return a, tea.Quit
	}
	if a.calendar.open {
		return a.updateCalendar(keyMsg)
	}
	if a.form.skillPick.open {
		closed, cmd := a.form.skillPick.update(keyMsg)
		if closed {
			a.form.skills = a.form.skillPick.selected
		}
		return a, cmd
	}
	if a.form.field == formSkills && a.confirmText == "" {
		switch keyMsg.String() {
		case "enter", "space":
			a.form.skillPick = newSkillPicker(a.projectSource(a.formProjectID()), a.form.skills)
			return a, textinput.Blink
		case "backspace", "delete":
			if n := len(a.form.skills); n > 0 {
				a.form.skills = a.form.skills[:n-1]
			}
			return a, nil
		}
	}
	if a.form.field == formDue && keyMsg.String() == "enter" && a.confirmText == "" {
		a.openCalendar()
		return a, nil
	}
	switch {
	case key.Matches(keyMsg, a.keys.Save):
		return a.saveForm()
	case a.confirmText != "":
		if key.Matches(keyMsg, a.keys.ConfirmYes) {
			a.confirmText = ""
			a.screen = screenNormal
			a.form.reset()
			return a, nil
		}
		if key.Matches(keyMsg, a.keys.ConfirmNo, a.keys.Cancel) {
			a.confirmText = ""
		}
		return a, nil
	case key.Matches(keyMsg, a.keys.Cancel):
		if a.form.dirty() {
			a.confirmText = "Discard unsaved changes?  y yes  n no"
			return a, nil
		}
		a.screen = screenNormal
		a.form.reset()
		return a, nil
	case key.Matches(keyMsg, a.keys.NextField):
		a.form.nextField(1)
		return a, nil
	case key.Matches(keyMsg, a.keys.PrevField):
		a.form.nextField(-1)
		return a, nil
	// h/l and ←/→ only change options on the Project and Priority fields;
	// in text fields they must reach the input as typing / cursor movement.
	case a.form.field.isChoice() && key.Matches(keyMsg, a.keys.CycleLeft):
		a.cycleFormChoice(-1)
		return a, nil
	case a.form.field.isChoice() && key.Matches(keyMsg, a.keys.CycleRight):
		a.cycleFormChoice(1)
		return a, nil
	}

	var cmd tea.Cmd
	switch a.form.field {
	case formTitle:
		a.form.title, cmd = a.form.title.Update(msg)
	case formDue:
		a.form.due, cmd = a.form.due.Update(msg)
	case formTags:
		if a.updateTagSuggestions(keyMsg) {
			return a, nil
		}
		a.form.tags, cmd = a.form.tags.Update(msg)
	case formNotes:
		if keyMsg.String() == "ctrl+p" {
			a.form.notesPreview = !a.form.notesPreview
			return a, nil
		}
		if a.form.notesPreview {
			return a, nil
		}
		if a.form.applyNotesShortcut(keyMsg.String()) {
			return a, nil
		}
		a.form.notes, cmd = a.form.notes.Update(msg)
	default:
		return a, nil
	}
	if a.form.field == formDue {
		a.form.dueError = ""
		if _, err := dateparse.Parse(time.Now(), a.form.due.Value()); err != nil {
			a.form.dueError = "cannot parse date"
		}
	}
	return a, cmd
}

func (a *App) cycleFormChoice(direction int) {
	switch a.form.field {
	case formProject:
		a.form.project = ((a.form.project+direction)%len(a.projects) + len(a.projects)) % len(a.projects)
	case formPriority:
		a.form.priority = ((a.form.priority+direction)%4 + 4) % 4
	case formAgent:
		options := len(a.form.agents) + 1 // none + installed agents
		a.form.agent = ((a.form.agent+direction)%options + options) % options
	}
}

func (a App) saveForm() (App, tea.Cmd) {
	if strings.TrimSpace(a.form.title.Value()) == "" {
		a.errorText = "Title is required"
		return a, nil
	}
	// With no project picked (there are none yet), the store makes one.
	projectID := int64(0)
	projectName := ""
	if a.form.project >= 0 && a.form.project < len(a.projects) {
		projectID = a.projects[a.form.project].ID
		projectName = a.projects[a.form.project].Name
	}
	task, tags, err := a.form.task(projectID)
	if err != nil {
		a.form.dueError = err.Error()
		return a, nil
	}
	task.ProjectName = projectName
	editing := a.form.editing != 0
	title := task.Title
	kind, withAgent := a.form.agentKind()
	// Choosing None drops an agent queued on the task.
	unqueue := editing && !withAgent && a.form.original.PendingAgent != "" && a.form.agentLocked() == ""
	// Leaving a queued agent as it was keeps it queued without a toast.
	keepQueued := editing && withAgent && kind.ID == a.form.original.PendingAgent
	if withAgent && a.projectSource(projectID) == "" {
		a.errorText = projectName + " has no source location for " + kind.Name + " to work in. Set it with e in the sidebar, or choose no agent"
		return a, nil
	}
	dbPath, session := a.dbPath, a.projectSession(task.ProjectID)
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var err error
		if editing {
			err = currentStore.UpdateTask(ctx, &task, tags)
		} else {
			err = currentStore.CreateTask(ctx, &task, tags)
		}
		if err != nil {
			return errorMsg{err}
		}
		if editing {
			if err := currentStore.SetTaskSkills(ctx, task.ID, task.Skills); err != nil {
				return errorMsg{err}
			}
		}
		saved := savedMsg{title: title, session: session}
		switch {
		case unqueue:
			if err := currentStore.SetPendingAgent(ctx, task.ID, ""); err != nil {
				return errorMsg{err}
			}
		case withAgent && !keepQueued:
			// The agent only starts on a started task; otherwise it waits
			// until the task is started.
			saved.agent = kind.Name
			started, err := agent.Assign(ctx, currentStore, dbPath, task.ID, kind.ID, startAgentRun)
			saved.agentErr, saved.queued = err, err == nil && !started
		}
		return saved
	}
}

func (a App) formOverlay() string { return a.overlay(a.formView()) }

// overlay centres modal over a dimmed copy of the main view, keeping the
// status bar and key hints live underneath.
func (a App) overlay(modal string) string {
	width, height := a.width, a.height
	if width <= 0 {
		width = 100
	}
	if height <= 0 {
		height = 30
	}
	modalWidth := lipgloss.Width(modal)
	modalLines := strings.Split(modal, "\n")

	base := a.normalView()
	if a.taskDetail.open {
		base = a.taskDetailScreen()
	}
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < height {
		baseLines = append(baseLines, strings.Repeat(" ", width))
	}
	// The status bar and key hints stay live below the modal; everything
	// above them is dimmed so the modal reads as the focus.
	backdropEnd := max(height-2-a.verticalMargin(), 0)
	dim := lipgloss.NewStyle().Foreground(c(dimColor))
	x := max((width-modalWidth)/2, 0)
	y := max((backdropEnd-len(modalLines))/2, 0)
	out := make([]string, height)
	for i := 0; i < height; i++ {
		if i >= backdropEnd {
			out[i] = baseLines[i]
			continue
		}
		plain := padRight(ansi.Strip(baseLines[i]), width)
		if i < y || i >= y+len(modalLines) {
			out[i] = dim.Render(plain)
			continue
		}
		line := modalLines[i-y]
		left := padRight(ansi.Cut(plain, 0, x), x)
		right := ansi.Cut(plain, x+lipgloss.Width(line), width)
		out[i] = dim.Render(left) + line + dim.Render(right)
	}
	return strings.Join(out, "\n")
}

// formLayout decides how roomy the form can be for a given terminal height.
type formLayout struct {
	boxed   bool // rounded boxes around inputs
	spaced  bool // blank lines between field groups
	padY    int  // vertical padding inside the modal
	notesH  int  // visible lines of the notes textarea
	columns bool
}

func layoutForHeight(height int) formLayout {
	vertical := 0
	if height >= 30 {
		vertical = 1
	}
	avail := height - 2 - 2*vertical
	switch {
	case avail >= 36:
		return formLayout{boxed: true, spaced: true, padY: 1, notesH: 3}
	case avail >= 27:
		padY := 0
		if avail >= 29 {
			padY = 1
		}
		return formLayout{boxed: true, padY: padY, notesH: clamp(avail-26-2*padY, 1, 3)}
	default:
		padY := 0
		if avail >= 22 {
			padY = 1
		}
		return formLayout{padY: padY, notesH: clamp(avail-17-2*padY, 1, 3)}
	}
}

func (a App) formView() string {
	f := a.form
	layout := layoutForHeight(a.height)
	modalWidth := a.formWidth()
	// Outer modal width includes border (2) and horizontal padding (6).
	innerWidth := max(modalWidth-8, 28)
	// The due field gets a little more room for its parsed-date preview.
	halfWidth := max((innerWidth-2)*9/20, 14)
	boxed := layout.boxed

	label := func(name string, focused bool) string {
		name = strings.ToUpper(name)
		if focused {
			return inputFocusedLabelStyle.Render("› " + name)
		}
		return inputLabelStyle.Render(name)
	}
	fieldStyle := func(focused bool) lipgloss.Style {
		if boxed {
			if focused {
				return inputFocusedBoxStyle
			}
			return inputBoxStyle
		}
		if focused {
			return inputFocusedBorderStyle
		}
		return inputBorderStyle
	}
	field := func(name, body string, focused bool, width int) string {
		wrapper := fieldStyle(focused).Width(width)
		return a.fixedWidth(label(name, focused)+"\n"+wrapper.Render(body), width)
	}
	bodyWidth := func(width int) int { return width - 4 }

	heading := brightStyle.Render("New task")
	if f.editing != 0 {
		heading = brightStyle.Render("Edit task")
	}
	hintText := mutedStyle.Render("esc to cancel")
	gap := max(innerWidth-lipgloss.Width(heading)-lipgloss.Width(hintText), 1)
	header := heading + strings.Repeat(" ", gap) + hintText

	// Project selector.
	arrows := mutedStyle.Render("‹ ›")
	if f.field == formProject {
		arrows = accentStyle.Render("‹ ›")
	}
	projectName := truncate(a.projectName(f.project), bodyWidth(halfWidth)-4)
	projectBody := textStyle.Render(projectName)
	projectBody = padRight(projectBody, bodyWidth(halfWidth)-3) + arrows
	project := field("Project", projectBody, f.field == formProject, halfWidth)

	// Due date with the parsed result inline after the typed text.
	preview := ""
	previewStyle := mutedStyle
	if parsed, err := dateparse.Parse(time.Now(), f.due.Value()); err != nil || f.dueError != "" {
		preview = "→ " + firstNonEmpty(f.dueError, "cannot parse")
		previewStyle = errorStyle
	} else if parsed != nil {
		preview = "→ " + dateparse.Preview(parsed)
	}
	due := f.due
	dueWidth := innerWidth - halfWidth - 2
	dueInner := bodyWidth(dueWidth)
	typed := lipgloss.Width(due.Value())
	if preview == "" || due.Value() == "" {
		typed = dueInner - 1
	}
	due.SetWidth(clamp(typed, 4, dueInner-1))
	dueBody := strings.TrimRight(due.View(), " ")
	if preview != "" {
		room := dueInner - lipgloss.Width(dueBody) - 2
		if room > 3 {
			dueBody += " " + previewStyle.Render(truncate(preview, room))
		}
	}
	dueField := field("Due", dueBody, f.field == formDue, dueWidth)
	projectDue := lipgloss.JoinHorizontal(lipgloss.Top, project, "  ", dueField)

	// Priority selector inline with the agent selector, aligned with Project | Due.
	priorityWidth := halfWidth
	agentWidth := dueWidth
	agentLabel := "Agent"
	if _, ok := f.agentKind(); ok && f.agentLocked() == "" {
		projectID := int64(0)
		if f.project >= 0 && f.project < len(a.projects) {
			projectID = a.projects[f.project].ID
		}
		if a.projectSource(projectID) != "" {
			agentLabel = sessionFieldLabel(a.projectSession(projectID), agentWidth)
		}
	}
	priorityAgent := lipgloss.JoinHorizontal(lipgloss.Top,
		field("Priority", a.formPriorityBody(bodyWidth(priorityWidth)), f.field == formPriority, priorityWidth), "  ",
		field(agentLabel, a.formAgentBody(bodyWidth(agentWidth)), f.field == formAgent, agentWidth))

	// Tags and skills share a row. Colourise known tags when the field isn't focused.
	tagsWidth := halfWidth
	tagsBody := f.tags.View()
	if f.field != formTags && strings.TrimSpace(f.tags.Value()) != "" {
		tagsBody = a.colorTags(f.tags.Value(), bodyWidth(tagsWidth))
	}
	// While typing, offer existing tags after the cursor: ↑/↓ pick, enter adds.
	if f.field == formTags {
		if suggestions := a.tagSuggestions(); len(suggestions) > 0 {
			tagsInner := bodyWidth(tagsWidth)
			tags := f.tags
			typed := lipgloss.Width(tags.Value()) + 1
			if typed < tagsInner-6 {
				tags.Placeholder = ""
				tags.SetWidth(max(typed, 1))
				body := ansi.Truncate(tags.View(), typed, "")
				room := tagsInner - lipgloss.Width(body) - 1
				tagsBody = padRight(body+" "+a.tagSuggestionView(suggestions, room), tagsInner)
			}
		}
	}

	// Buttons.
	var cancel, save string
	if boxed {
		cancel = buttonStyle.Render("Cancel")
		save = solidButton("Save ctrl+s")
	} else {
		cancel = mutedStyle.Padding(0, 1).Render("Cancel")
		save = paint(lipgloss.NewStyle().Foreground(c(colorPalette.Background)).Bold(true).Padding(0, 1).Render("Save ctrl+s"), colorPalette.Accent)
	}
	buttons := a.rightAlignBlock(lipgloss.JoinHorizontal(lipgloss.Center, cancel, "  ", save), innerWidth)

	notesLabel := label("Notes", f.field == formNotes)
	if f.field == formNotes {
		mode := mutedStyle.Render("Write") + faintStyle.Render("·") + faintStyle.Render("Preview")
		if f.notesPreview {
			mode = faintStyle.Render("Write") + faintStyle.Render("·") + accentStyle.Render("Preview")
		}
		hints := mode + "  " + faintStyle.Render("^p preview · alt+b/i/c/h/t")
		room := innerWidth - lipgloss.Width(notesLabel) - 2
		if room >= lipgloss.Width(hints) {
			notesLabel += strings.Repeat(" ", innerWidth-lipgloss.Width(notesLabel)-lipgloss.Width(hints)) + hints
		} else if short := mode + " " + faintStyle.Render("^p"); room >= lipgloss.Width(short) {
			notesLabel += strings.Repeat(" ", innerWidth-lipgloss.Width(notesLabel)-lipgloss.Width(short)) + short
		}
	}
	notesBody := f.notes.View()
	if f.notesPreview {
		notesW := bodyWidth(innerWidth)
		rendered := renderNotes(f.notes.Value(), notesW)
		if strings.TrimSpace(f.notes.Value()) == "" {
			rendered = mutedStyle.Render("Nothing to preview — press ctrl+p to write")
		}
		notesBody = strings.Join(fitLines(strings.Split(rendered, "\n"), notesW, max(f.notes.Height(), 1)), "\n")
	}
	notesField := a.fixedWidth(notesLabel+"\n"+fieldStyle(f.field == formNotes).Width(innerWidth).Render(notesBody), innerWidth)

	groups := []string{
		field("Title", f.title.View(), f.field == formTitle, innerWidth),
		projectDue,
		priorityAgent,
		lipgloss.JoinHorizontal(lipgloss.Top,
			field("Tags", tagsBody, f.field == formTags, tagsWidth), "  ",
			field("Skills", a.formSkillsBody(bodyWidth(dueWidth)), f.field == formSkills, dueWidth)),
		notesField,
		buttons,
	}
	content := []string{header}
	if boxed {
		content = append(content, "")
	}
	for i, group := range groups {
		if layout.spaced && i > 0 {
			content = append(content, "")
		}
		content = append(content, group)
	}
	if a.confirmText != "" {
		content = append(content, confirmBox(a.confirmText, innerWidth))
	}
	body := lipgloss.JoinVertical(lipgloss.Left, content...)
	inner := lipgloss.NewStyle().Padding(layout.padY, 3).Width(modalWidth - 2).Render(a.fixedWidth(body, innerWidth))
	return paint(formModalStyle.Render(inner), colorPalette.Surface)
}

// solidButton draws a filled button three rows tall using half blocks for the
// top and bottom edges so it lines up with bordered buttons beside it.
func solidButton(label string) string {
	width := lipgloss.Width(label) + 4
	edge := lipgloss.NewStyle().Foreground(c(colorPalette.Accent))
	middle := paint(lipgloss.NewStyle().Foreground(c(colorPalette.Background)).Bold(true).Render("  "+label+"  "), colorPalette.Accent)
	if noColor() {
		return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).Render(label)
	}
	return strings.Join([]string{
		edge.Render(strings.Repeat("▄", width)),
		middle,
		edge.Render(strings.Repeat("▀", width)),
	}, "\n")
}

func (a App) colorTags(value string, width int) string {
	colors := make(map[string]string, len(a.tags))
	for _, tag := range a.tags {
		colors[strings.ToLower(tag.Name)] = tag.Color
	}
	parts := strings.Fields(value)
	out := make([]string, 0, len(parts))
	used := 0
	for _, part := range parts {
		if used+lipgloss.Width(part) > width {
			out = append(out, mutedStyle.Render("…"))
			break
		}
		used += lipgloss.Width(part) + 1
		name := strings.ToLower(strings.TrimPrefix(part, "#"))
		out = append(out, tagColor(colors[name]).Render(part))
	}
	return strings.Join(out, " ")
}

func (a App) rightAlignBlock(block string, width int) string {
	lines := strings.Split(block, "\n")
	for i, line := range lines {
		gap := max(width-lipgloss.Width(line), 0)
		lines[i] = strings.Repeat(" ", gap) + line
	}
	return strings.Join(lines, "\n")
}

func (a App) formUsesBoxes() bool { return layoutForHeight(a.height).boxed }

func (a App) fixedWidth(content string, width int) string {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		missing := width - lipgloss.Width(line)
		if missing > 0 {
			line += strings.Repeat(" ", missing)
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

func (a App) projectName(index int) string {
	if index >= 0 && index < len(a.projects) {
		return a.projects[index].Name
	}
	return store.DefaultProjectName
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// formPriorityBody draws the priority selector: ←/→ cycles None → Low →
// Medium → High, inline alongside the agent selector.
func (a App) formPriorityBody(width int) string {
	f := a.form
	names := []string{"· None", "! Low", "!! Medium", "!!! High"}
	colors := []string{colorPalette.Muted, colorPalette.Low, colorPalette.Medium, colorPalette.Danger}
	idx := clamp(f.priority, 0, len(names)-1)
	style := lipgloss.NewStyle().Foreground(c(colors[idx]))
	if idx > 0 {
		style = style.Bold(true)
	} else if f.field == formPriority {
		style = textStyle
	}
	arrows := mutedStyle.Render("‹ ›")
	if f.field == formPriority {
		arrows = accentStyle.Render("‹ ›")
	}
	return padRight(style.Render(truncate(names[idx], max(width-4, 4))), max(width-3, 1)) + arrows
}

// formAgentBody draws the agent selector: ←/→ picks an installed agent to
// hand the task to once it is started. While an agent works on the task, or the
// task is done, it shows that instead.
func (a App) formAgentBody(width int) string {
	f := a.form
	if locked := f.agentLocked(); locked != "" {
		return mutedStyle.Render(truncate(locked, width))
	}
	if len(f.agents) == 0 {
		return mutedStyle.Render(truncate("None installed", width))
	}
	arrows := mutedStyle.Render("‹ ›")
	if f.field == formAgent {
		arrows = accentStyle.Render("‹ ›")
	}
	name, style := "None", mutedStyle
	if kind, ok := f.agentKind(); ok {
		name, style = kind.Name, textStyle
		projectID := int64(0)
		if f.project >= 0 && f.project < len(a.projects) {
			projectID = a.projects[f.project].ID
		}
		switch {
		case a.projectSource(projectID) == "":
			name, style = kind.Name+" · no source", errorStyle
		case a.projectAccess(projectID) == model.AccessFull:
			// Full access is the default; say so where the agent is chosen.
			name, style = kind.Name+" · full access", warningStyle()
		}
	}
	return padRight(style.Render(truncate(name, width-4)), width-3) + arrows
}

// formProjectID is the ID of the project picked in the form, or 0.
func (a App) formProjectID() int64 {
	if a.form.project >= 0 && a.form.project < len(a.projects) {
		return a.projects[a.form.project].ID
	}
	return 0
}

// formSkillsBody draws the Skills field: the picked skills, or a hint to
// pick some with enter.
func (a App) formSkillsBody(width int) string {
	f := a.form
	if len(f.skills) == 0 {
		text := "None"
		if f.field == formSkills {
			text = "enter to pick"
		}
		return mutedStyle.Render(truncate(text, width))
	}
	return accentStyle.Render(truncate(skillsText(f.skills), width))
}
