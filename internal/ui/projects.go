package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// selectedProject returns the project highlighted in the sidebar.
func (a App) selectedProject() (model.Project, bool) {
	if a.project < 0 || a.project >= len(a.projects) {
		return model.Project{}, false
	}
	return a.projects[a.project], true
}

func isInbox(project model.Project) bool { return strings.EqualFold(project.Name, "Inbox") }

func (a App) inboxID() int64 {
	for _, project := range a.projects {
		if isInbox(project) {
			return project.ID
		}
	}
	return 0
}

// startProjectEdit opens the inline sidebar input for a new project or for
// renaming the selected one.
func (a App) startProjectEdit(mode projectEditMode) (tea.Model, tea.Cmd) {
	a.projectInput.Reset()
	a.projectEditID = 0
	if mode == projectEditRename {
		project, ok := a.selectedProject()
		if !ok {
			return a, nil
		}
		if isInbox(project) {
			a.errorText = "Inbox can't be renamed"
			return a, nil
		}
		a.projectEditID = project.ID
		a.projectInput.SetValue(project.Name)
		a.projectInput.CursorEnd()
	}
	a.errorText = ""
	a.projectEdit = mode
	a.projectInput.Focus()
	return a, textinput.Blink
}

func (a *App) stopProjectEdit() {
	a.projectEdit = projectEditNone
	a.projectEditID = 0
	a.projectInput.Blur()
	a.projectInput.Reset()
}

func (a App) updateProjectInput(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		a.stopProjectEdit()
		a.errorText = ""
		return a, nil
	case "enter":
		return a.saveProject()
	}
	var cmd tea.Cmd
	a.projectInput, cmd = a.projectInput.Update(msg)
	a.errorText = ""
	return a, cmd
}

func (a App) saveProject() (tea.Model, tea.Cmd) {
	if a.projectEdit == projectEditTag {
		return a.saveTagRename()
	}
	name := strings.Join(strings.Fields(a.projectInput.Value()), " ")
	if name == "" {
		a.errorText = "Project name can't be empty"
		return a, nil
	}
	for _, project := range a.projects {
		if strings.EqualFold(project.Name, name) && project.ID != a.projectEditID {
			a.errorText = fmt.Sprintf("A project named %q already exists", project.Name)
			return a, nil
		}
	}
	mode, id := a.projectEdit, a.projectEditID
	a.stopProjectEdit()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if mode == projectEditRename {
			if err := currentStore.RenameProject(ctx, id, name); err != nil {
				return errorMsg{err}
			}
			return projectSavedMsg{selectID: id, message: "✓ Renamed project to " + name}
		}
		project, err := currentStore.CreateProject(ctx, name)
		if err != nil {
			return errorMsg{err}
		}
		return projectSavedMsg{selectID: project.ID, message: "✓ Created project " + project.Name}
	}
}

func (a App) confirmDeleteProject() (tea.Model, tea.Cmd) {
	project, ok := a.selectedProject()
	if !ok {
		return a, nil
	}
	if isInbox(project) {
		a.errorText = "Inbox can't be deleted"
		return a, nil
	}
	a.confirmProjectID = project.ID
	a.confirmText = fmt.Sprintf("Delete “%s”? Tasks move to Inbox.  y yes  n no", titleLine(project.Name, 30))
	return a, nil
}

func (a App) deleteProjectConfirmed() (tea.Model, tea.Cmd) {
	id, inbox := a.confirmProjectID, a.inboxID()
	name := ""
	if index := projectIndexByID(a.projects, id); index < len(a.projects) {
		name = a.projects[index].Name
	}
	a.confirmText = ""
	a.confirmProjectID = 0
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		moved, err := currentStore.DeleteProject(ctx, id)
		if err != nil {
			return errorMsg{err}
		}
		message := "✓ Deleted project " + name
		if moved == 1 {
			message += " · 1 task moved to Inbox"
		} else if moved > 1 {
			message += fmt.Sprintf(" · %d tasks moved to Inbox", moved)
		}
		return projectSavedMsg{selectID: inbox, message: message}
	}
}
