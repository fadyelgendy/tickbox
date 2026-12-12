package ui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"
)

// refreshInterval is how often tickbox checks whether another process (an
// AI agent through `tickbox mcp`, or another tickbox) changed the database.
var refreshInterval = time.Second

type refreshTickMsg struct{}

type dataVersionMsg struct {
	version int64
	err     error
}

func refreshTick() tea.Cmd {
	return tea.Tick(refreshInterval, func(time.Time) tea.Msg { return refreshTickMsg{} })
}

func checkDataVersion() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		version, err := currentStore.DataVersion(ctx)
		return dataVersionMsg{version: version, err: err}
	}
}

// refreshBlocked reports whether a dialog holding list positions is open;
// reloading under it could make it act on the wrong task or project. The
// refresh waits until the dialog closes.
func (a App) refreshBlocked() bool {
	return a.screen == screenForm || a.settings.open || a.picker.open ||
		a.agentDialog.open || a.confirmText != "" || a.projectEdit != projectEditNone ||
		a.kanban.filtering
}

func (a App) updateDataVersion(msg dataVersionMsg) (tea.Model, tea.Cmd) {
	next := refreshTick()
	if msg.err != nil {
		return a, next // try again next tick
	}
	if !a.haveDataVersion {
		a.dataVersion, a.haveDataVersion = msg.version, true
		return a, next
	}
	if msg.version == a.dataVersion || a.refreshBlocked() {
		return a, next
	}
	a.dataVersion = msg.version
	// Keep the same task and project selected even if the change reorders
	// the lists.
	a.follow = &selectionAnchor{}
	if project, ok := a.selectedProject(); ok {
		a.follow.projectID = project.ID
	}
	if task := a.selectedTask(); task != nil {
		a.follow.taskID = task.ID
	}
	return a, tea.Batch(next, loadSnapshot(a.currentFilter()))
}

// selectionAnchor is the selection to restore after a reload.
type selectionAnchor struct {
	projectID int64
	taskID    int64
}

// restoreSelection moves the cursors back onto the anchored project and
// task if they still exist.
func (a *App) restoreSelection(anchor selectionAnchor) {
	if index := projectIndexByID(a.projects, anchor.projectID); index < len(a.projects) && a.projects[index].ID == anchor.projectID {
		a.project = index
	}
	for i, task := range a.tasks {
		if task.ID == anchor.taskID {
			a.selected = i
			return
		}
	}
}
