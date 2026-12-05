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

// sidebarTagSelected returns the tag under the sidebar cursor.
func (a App) sidebarTagSelected() (model.Tag, bool) {
	if a.sidebarTag < 0 || a.sidebarTag >= len(a.tags) {
		return model.Tag{}, false
	}
	return a.tags[a.sidebarTag], true
}

// toggleSidebarTagFilter filters the task list by the tag under the cursor,
// or clears the filter if that tag is already active.
func (a App) toggleSidebarTagFilter() (tea.Model, tea.Cmd) {
	tag, ok := a.sidebarTagSelected()
	if !ok {
		return a, nil
	}
	if strings.EqualFold(a.tagFilter, tag.Name) {
		a.tagFilter = ""
	} else {
		a.tagFilter = tag.Name
	}
	a.selected = 0
	return a, loadSnapshot(a.currentFilter())
}

func (a App) startTagRename() (tea.Model, tea.Cmd) {
	tag, ok := a.sidebarTagSelected()
	if !ok {
		return a, nil
	}
	a.errorText = ""
	a.projectEdit = projectEditTag
	a.projectEditID = tag.ID
	a.projectInput.SetValue(tag.Name)
	a.projectInput.CursorEnd()
	a.projectInput.Focus()
	return a, textinput.Blink
}

func (a App) saveTagRename() (tea.Model, tea.Cmd) {
	name := strings.TrimPrefix(strings.TrimSpace(a.projectInput.Value()), "#")
	if name == "" || strings.ContainsAny(name, " \t#") {
		a.errorText = "Tag name must be a single word"
		return a, nil
	}
	id := a.projectEditID
	oldName := ""
	for _, tag := range a.tags {
		if tag.ID == id {
			oldName = tag.Name
		} else if strings.EqualFold(tag.Name, name) {
			a.errorText = fmt.Sprintf("Tag #%s already exists", tag.Name)
			return a, nil
		}
	}
	a.stopProjectEdit()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.RenameTag(ctx, id, name); err != nil {
			return errorMsg{err}
		}
		return tagSavedMsg{oldName: oldName, newName: name, message: "✓ Renamed #" + oldName + " to #" + name}
	}
}

func (a App) confirmDeleteTag() (tea.Model, tea.Cmd) {
	tag, ok := a.sidebarTagSelected()
	if !ok {
		return a, nil
	}
	a.confirmTagID = tag.ID
	a.confirmText = fmt.Sprintf("Delete “#%s”? It's removed from its tasks.  y yes  n no", titleLine(tag.Name, 30))
	return a, nil
}

func (a App) deleteTagConfirmed() (tea.Model, tea.Cmd) {
	id := a.confirmTagID
	name := ""
	for _, tag := range a.tags {
		if tag.ID == id {
			name = tag.Name
		}
	}
	a.confirmText = ""
	a.confirmTagID = 0
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		detached, err := currentStore.DeleteTag(ctx, id)
		if err != nil {
			return errorMsg{err}
		}
		message := "✓ Deleted #" + name
		if detached == 1 {
			message += " · removed from 1 task"
		} else if detached > 1 {
			message += fmt.Sprintf(" · removed from %d tasks", detached)
		}
		return tagSavedMsg{oldName: name, message: message}
	}
}
