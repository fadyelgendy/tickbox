package ui

import "charm.land/bubbles/v2/key"

type keymap struct {
	Up         key.Binding
	Down       key.Binding
	Top        key.Binding
	Bottom     key.Binding
	NextPane   key.Binding
	PrevPane   key.Binding
	ViewAll    key.Binding
	ViewToday  key.Binding
	ViewNext   key.Binding
	Add        key.Binding
	Edit       key.Binding
	Toggle     key.Binding
	Space      key.Binding
	Delete     key.Binding
	Priority   key.Binding
	Move       key.Binding
	Undo       key.Binding
	Filter     key.Binding
	TagFilter  key.Binding
	Sort       key.Binding
	Timer      key.Binding
	Report     key.Binding
	HideDone   key.Binding
	Clear      key.Binding
	Help       key.Binding
	Assistant  key.Binding
	Quit       key.Binding
	Enter      key.Binding
	Save       key.Binding
	Cancel     key.Binding
	NextField  key.Binding
	PrevField  key.Binding
	CycleLeft  key.Binding
	CycleRight key.Binding
	ConfirmYes key.Binding
	ConfirmNo  key.Binding

	NewProject    key.Binding
	RenameProject key.Binding
	ToggleTags    key.Binding

	Agent    key.Binding
	AgentLog key.Binding
	Files    key.Binding
}

func newKeymap() keymap {
	return keymap{
		Up:         key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
		Top:        key.NewBinding(key.WithKeys("g"), key.WithHelp("g", "top")),
		Bottom:     key.NewBinding(key.WithKeys("G"), key.WithHelp("G", "bottom")),
		NextPane:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "switch pane")),
		PrevPane:   key.NewBinding(key.WithKeys("shift+tab", "backtab")),
		ViewAll:    key.NewBinding(key.WithKeys("1")),
		ViewToday:  key.NewBinding(key.WithKeys("2")),
		ViewNext:   key.NewBinding(key.WithKeys("3")),
		Add:        key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "add")),
		Edit:       key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
		Toggle:     key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "toggle done")),
		Space:      key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "toggle done")),
		Delete:     key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete")),
		Priority:   key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "priority")),
		Move:       key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "move to project")),
		Undo:       key.NewBinding(key.WithKeys("u"), key.WithHelp("u", "undo")),
		Filter:     key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter")),
		TagFilter:  key.NewBinding(key.WithKeys("#"), key.WithHelp("#", "tag filter")),
		Sort:       key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "sort")),
		Timer:      key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "start/stop timer")),
		Report:     key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "time report")),
		HideDone:   key.NewBinding(key.WithKeys("h"), key.WithHelp("h", "hide done")),
		Clear:      key.NewBinding(key.WithKeys("esc")),
		Help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Assistant:  key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("ctrl+g", "ask AI")),
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Enter:      key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details")),
		Save:       key.NewBinding(key.WithKeys("ctrl+s"), key.WithHelp("ctrl+s", "save")),
		Cancel:     key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		NextField:  key.NewBinding(key.WithKeys("tab")),
		PrevField:  key.NewBinding(key.WithKeys("shift+tab", "backtab")),
		CycleLeft:  key.NewBinding(key.WithKeys("left", "h")),
		CycleRight: key.NewBinding(key.WithKeys("right", "l")),
		ConfirmYes: key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "yes")),
		ConfirmNo:  key.NewBinding(key.WithKeys("n", "esc"), key.WithHelp("n", "no")),

		NewProject:    key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "new project")),
		RenameProject: key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename")),
		ToggleTags:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "show/hide tags")),

		Agent:    key.NewBinding(key.WithKeys("A"), key.WithHelp("A", "agent")),
		AgentLog: key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "agent log")),
		Files:    key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "attachments")),
	}
}

func sidebarHelp(keys keymap, onTag bool, project int) []key.Binding {
	if onTag {
		filter := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "filter by tag"))
		rename := key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "rename tag"))
		remove := key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete tag"))
		return []key.Binding{keys.Up, keys.Down, filter, rename, remove, keys.ToggleTags, keys.NextPane, keys.Help, keys.Quit}
	}
	if project == sidebarAgents {
		open := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open agents"))
		return []key.Binding{keys.Up, keys.Down, open, keys.NewProject, keys.ToggleTags, keys.NextPane, keys.Help, keys.Quit}
	}
	if project == sidebarHome {
		return []key.Binding{keys.Up, keys.Down, keys.NewProject, keys.ToggleTags, keys.NextPane, keys.Help, keys.Quit}
	}
	deleteProject := key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete project"))
	settings := key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "agent settings"))
	return []key.Binding{keys.Up, keys.Down, keys.NewProject, keys.RenameProject, settings, deleteProject, keys.ToggleTags, keys.NextPane, keys.Help, keys.Quit}
}

func shortHelp(keys keymap) []key.Binding {
	return []key.Binding{keys.Up, keys.Down, keys.Add, keys.Edit, keys.Toggle, keys.Timer, keys.Delete, keys.Filter, keys.NextPane, keys.Assistant, keys.Help, keys.Quit}
}
