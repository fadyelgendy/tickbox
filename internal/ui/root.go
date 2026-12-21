package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

type screen int

const (
	screenNormal screen = iota
	screenForm
)

type focusPane int

const (
	paneList focusPane = iota
	paneSidebar
	paneDetail
)

type viewTab int

const (
	tabAll viewTab = iota
	tabToday
	tabUpcoming
	tabDone
)

const (
	toastDuration = 3 * time.Second
	undoCapacity  = 25
)

type snapshotMsg struct {
	tasks    []model.Task
	projects []model.Project
	tags     []model.Tag
	stats    store.Stats
	// charts is what Home's charts show; it is only loaded on Home.
	charts  store.Charts
	running []runningTimer
	// active is every task being worked on, across all projects.
	active []model.Task
	// completions summarises finished work, to ring when it changes.
	completions store.Completions
	// questions are new questions agents are waiting on the user for.
	questions []store.QuestionAlert
	err       error
}

// runningTimer is a work session currently being timed, which may belong
// to a task outside the current view. Several tasks can be timed at once.
type runningTimer struct {
	entry model.TimeEntry
	title string
}

// timerTickMsg redraws the elapsed time while a timer runs.
type timerTickMsg struct{}

const timerTickInterval = time.Second

type actionDoneMsg struct {
	message string
	undo    UndoAction
	// err is shown once the list reloads, for a step that failed after the
	// action itself succeeded.
	err string
}

type undoDoneMsg struct{ message string }

// savedMsg reports a saved task. agent names the agent asked to start on a
// new task; agentErr is set if it couldn't start.
type savedMsg struct {
	title    string
	agent    string
	queued   bool // the agent waits for the task to be started
	session  model.AgentSession
	agentErr error
}

type errorMsg struct{ err error }

type toastExpiredMsg struct{ id int }

// projectSavedMsg reports a finished project create/rename/delete. selectID
// is the project to select once the project list has been reloaded.
type projectSavedMsg struct {
	selectID int64
	message  string
}

type projectEditMode int

const (
	projectEditNone projectEditMode = iota
	projectEditNew
	projectEditRename
	projectEditTag // renaming the tag under the sidebar cursor
)

// tagSavedMsg reports a finished tag rename or delete so an active tag
// filter can follow the change.
type tagSavedMsg struct {
	oldName string
	newName string // empty when the tag was deleted
	message string
}

type UndoAction struct {
	Kind   string
	Before model.Task
	Label  string
}

type taskRow struct {
	task    model.Task
	section string
}

type App struct {
	store     *store.Store
	dbPath    string
	keys      keymap
	helpModel help.Model
	viewport  viewport.Model
	filter    textinput.Model
	form      formModel

	width     int
	height    int
	screen    screen
	focus     focusPane
	helpOpen  bool
	filtering bool
	filterTag bool

	tasks    []model.Task
	projects []model.Project
	tags     []model.Tag
	stats    store.Stats
	charts   store.Charts

	view         viewTab
	project      int
	selected     int
	sort         store.Sort
	hideDone     bool
	detailPinned bool
	query        string
	tagFilter    string
	errorText    string
	toast        string
	toastID      int
	toastUndo    bool
	confirmText  string
	undoStack    []UndoAction

	projectInput     textinput.Model
	projectEdit      projectEditMode
	projectEditID    int64
	confirmProjectID int64
	pendingProjectID int64

	// sidebarTag is the index of the tag under the sidebar cursor, or -1
	// while the cursor is on the project list.
	sidebarTag   int
	confirmTagID int64
	// showTags expands the TAGS section of the sidebar; it starts hidden.
	showTags bool
	// agentCursor selects an agent on the Agents screen.
	agentCursor int

	picker      projectPicker
	calendar    calendar
	settings    projectSettings
	agentCfg    agentSettings
	agentDialog agentDialog
	logView     logViewer
	taskDetail  taskDetailScreen
	assistant   assistantPanel
	kanban      kanbanScreen
	files       filesScreen
	upd         updateOffer

	running      []runningTimer
	active       []model.Task
	timerTicking bool
	// alerts spots finished work across reloads; a pointer, so copies of
	// the model share it.
	alerts *alert.Watcher
	report reportState

	// dataVersion is the database's last seen PRAGMA data_version, used to
	// spot changes made by other processes such as AI agents.
	dataVersion     int64
	haveDataVersion bool
	// follow, when set, is the selection to restore after the next reload.
	follow *selectionAnchor
	// errorAfterLoad is shown once the next reload finishes; reloads clear
	// errorText, so a message set before one would vanish at once.
	errorAfterLoad string
}

func New(db *store.Store, dbPath string) App {
	keys := newKeymap()
	filter := textinput.New()
	filter.Placeholder = "fuzzy filter…"
	filter.Prompt = "/"
	form := newForm()
	projectInput := textinput.New()
	projectInput.Prompt = ""
	projectInput.Placeholder = "project name"
	projectInput.CharLimit = store.MaxProjectName
	vp := viewport.New()
	vp.SoftWrap = true
	help := help.New()
	help.Styles.ShortKey = keyStyle
	help.Styles.ShortDesc = mutedStyle
	help.Styles.ShortSeparator = faintStyle
	help.Styles.Ellipsis = faintStyle
	currentStore = db
	app := App{
		store:     db,
		dbPath:    dbPath,
		keys:      keys,
		helpModel: help,
		assistant: newAssistantPanel(),
		viewport:  vp,
		filter:    filter,
		form:      form,

		projectInput: projectInput,
		picker:       newProjectPicker(),
		kanban:       newKanbanScreen(),
		project:      sidebarHome, // the app opens on Home
		sidebarTag:   -1,
		focus:        paneList,
		sort:         store.SortDue,
		alerts:       &alert.Watcher{},
	}
	return app
}

func (a App) Init() tea.Cmd {
	return tea.Batch(loadSnapshot(a.currentFilter()), checkDataVersion(), checkForUpdate())
}

func (a App) currentFilter() store.TaskFilter {
	if a.kanban.open {
		var projectID *int64
		if a.kanban.projectID > 0 {
			id := a.kanban.projectID
			projectID = &id
		}
		return store.TaskFilter{
			ProjectID:   projectID,
			View:        store.ViewAll,
			Query:       a.kanban.query,
			Tag:         a.kanban.tag,
			HideDone:    false,
			Sort:        a.kanban.sort,
			AllProjects: true,
		}
	}
	var projectID *int64
	// Tags cut across projects, so a tag filter searches every project.
	if a.tagFilter == "" && a.project >= 0 && a.project < len(a.projects) {
		id := a.projects[a.project].ID
		projectID = &id
	}
	view := store.ViewAll
	switch a.view {
	case tabToday:
		view = store.ViewToday
	case tabUpcoming:
		view = store.ViewUpcoming
	case tabDone:
		view = store.ViewDone
	}
	return store.TaskFilter{
		ProjectID: projectID,
		View:      view,
		Query:     a.query,
		Tag:       a.tagFilter,
		HideDone:  a.hideDone && view == store.ViewAll,
		Sort:      a.sort,
	}
}

func loadSnapshot(filter store.TaskFilter) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		// Runs whose runner died (a crash or reboot) are marked failed.
		_, _ = reapAgentRuns(ctx, currentStore)
		projects, err := aProjects(ctx)
		if err != nil {
			return errorMsg{err}
		}
		// Without a project or tag, Home is showing; it lists the running
		// tasks instead.
		home := !filter.AllProjects && filter.ProjectID == nil && filter.Tag == ""
		var tasks []model.Task
		if !home {
			if tasks, err = aTasks(ctx, filter); err != nil {
				return errorMsg{err}
			}
		}
		tags, err := aTags(ctx)
		if err != nil {
			return errorMsg{err}
		}
		stats, err := store.Counters(ctx, storeSnapshot(ctx))
		if err != nil {
			return errorMsg{err}
		}
		running, err := loadRunningTimers(ctx)
		if err != nil {
			return errorMsg{err}
		}
		completions, err := currentStore.Completions(ctx)
		if err != nil {
			return errorMsg{err}
		}
		active, err := currentStore.RunningTasks(ctx)
		if err != nil {
			return errorMsg{err}
		}
		var charts store.Charts
		if home {
			tasks = active
			if charts, err = currentStore.HomeCharts(ctx, time.Now()); err != nil {
				return errorMsg{err}
			}
		}
		var questions []store.QuestionAlert
		if currentStore != nil {
			questions = questionWatcher.Check(ctx, currentStore)
		}
		return snapshotMsg{tasks: tasks, projects: projects, tags: tags, stats: stats, charts: charts, running: running, active: active, completions: completions, questions: questions}
	}
}

// These thin wrappers make the snapshot command explicit while retaining store ownership.
func aTasks(ctx context.Context, filter store.TaskFilter) ([]model.Task, error) {
	return currentStore.Tasks(ctx, filter)
}

func aProjects(ctx context.Context) ([]model.Project, error) { return currentStore.Projects(ctx) }

func aTags(ctx context.Context) ([]model.Tag, error) { return currentStore.Tags(ctx) }

func storeSnapshot(ctx context.Context) *store.Store { return currentStore }

func loadRunningTimers(ctx context.Context) ([]runningTimer, error) {
	entries, err := currentStore.RunningEntries(ctx)
	if err != nil {
		return nil, err
	}
	var out []runningTimer
	for _, entry := range entries {
		task, err := currentStore.Task(ctx, entry.TaskID)
		if err != nil {
			return nil, err
		}
		out = append(out, runningTimer{entry: entry, title: task.Title})
	}
	return out, nil
}

// runningTimerFor returns the timer running on a task, or nil.
func (a App) runningTimerFor(taskID int64) *runningTimer {
	for i := range a.running {
		if a.running[i].entry.TaskID == taskID {
			return &a.running[i]
		}
	}
	return nil
}

func timerTick() tea.Cmd {
	return tea.Tick(timerTickInterval, func(time.Time) tea.Msg { return timerTickMsg{} })
}

// startTimerTicks begins the redraw loop if a timer runs and no loop is
// already going, so there is never more than one tick chain.
func (a *App) startTimerTicks() tea.Cmd {
	if len(a.running) == 0 || a.timerTicking {
		return nil
	}
	a.timerTicking = true
	return timerTick()
}

var currentStore *store.Store

func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		if a.width >= 100 {
			a.detailPinned = false
		}
		a.refreshLayout()
		if a.settings.open {
			a.sizeProjectSettings()
		}
		if a.agentCfg.open {
			a.sizeAgentSettings()
		}
		if a.logView.open {
			a.sizeLogViewer()
		}
		if a.taskDetail.open {
			a.sizeTaskDetail()
			a.refreshTaskDetailContent()
		}
		a.sizeAssistant()
		a.refreshAssistantContent()
		if a.files.open {
			a.sizeFiles()
			return a, a.loadPreview()
		}
		return a, nil

	case agentStartedMsg:
		cmd := a.showToast(agentToast(msg))
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case agentUnassignedMsg:
		cmd := a.showToast("✓ Unassigned " + msg.name)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case answeredMsg:
		cmd := a.showToast(answeredToast(msg))
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case agentStoppedMsg:
		cmd := a.showToast("■ Stopped " + msg.name)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case logLoadedMsg:
		return a.updateLogLoaded(msg)

	case taskDetailLogMsg:
		return a.updateTaskDetailLog(msg)

	case taskDetailTaskMsg:
		return a.updateTaskDetailTask(msg)

	case chatLoadedMsg:
		return a.updateChatLoaded(msg)

	case chatSentMsg:
		return a.updateChatSent(msg)

	case chatActionMsg:
		return a.updateChatAction(msg)

	case filesTaskMsg:
		return a.updateFilesTask(msg)

	case filesChangedMsg:
		return a.updateFilesChanged(msg)

	case previewMsg:
		return a.updatePreview(msg)

	case projectSettingsSavedMsg:
		if msg.created {
			a.pendingProjectID = msg.id
		}
		if msg.err != nil {
			a.settings.errorText = msg.err.Error()
			if msg.created {
				// The project exists now; the dialog edits its settings.
				a.settings.creating = false
				a.settings.projectID = msg.id
				a.settings.name = strings.Join(strings.Fields(a.settings.nameInput.Value()), " ")
				a.settings.focus(settingsSource)
				a.sizeProjectSettings()
				return a, loadSnapshot(a.currentFilter())
			}
			return a, nil
		}
		a.settings = projectSettings{}
		cmd := a.showToast(msg.message)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case agentSettingsSavedMsg:
		if msg.err != nil {
			a.agentCfg.errorText = msg.err.Error()
			return a, nil
		}
		a.agentCfg = agentSettings{}
		cmd := a.showToast(msg.message)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case errorMsg:
		a.errorText = msg.err.Error()
		return a, nil

	case updateFoundMsg:
		a.upd = updateOffer{release: msg.release, open: true}
		return a, nil

	case updateInstalledMsg:
		a.upd.installing = false
		if msg.err != nil {
			a.upd.errorText = msg.err.Error()
			a.upd.open = true
			return a, nil
		}
		a.upd.installed = true
		a.upd.open = true
		return a, nil

	case snapshotMsg:
		if msg.err != nil {
			a.errorText = msg.err.Error()
			return a, nil
		}
		a.errorText, a.errorAfterLoad = a.errorAfterLoad, ""
		a.tasks, a.projects, a.tags, a.stats, a.charts = msg.tasks, msg.projects, msg.tags, msg.stats, msg.charts
		a.running, a.active = msg.running, msg.active
		tick := a.startTimerTicks()
		if n := a.alerts.ObserveCount(msg.completions); n > 0 {
			if SoundAlerts {
				tick = tea.Batch(tick, playAlert)
			}
			if Notifications {
				tick = tea.Batch(tick, notifyFinished(n))
			}
		}
		if len(msg.questions) > 0 {
			if SoundAlerts {
				tick = tea.Batch(tick, playAlert)
			}
			if Notifications {
				tick = tea.Batch(tick, notifyQuestions(msg.questions))
			}
		}
		if a.follow != nil {
			a.restoreSelection(*a.follow)
			a.follow = nil
		}
		if a.project >= len(a.projects) {
			a.project = sidebarHome
		}
		if a.sidebarTag >= len(a.tags) {
			a.sidebarTag = len(a.tags) - 1
		}
		if a.pendingProjectID != 0 {
			// A project was just created, renamed or deleted: select the
			// target project and reload its tasks.
			a.project = projectIndexByID(a.projects, a.pendingProjectID)
			a.pendingProjectID = 0
			a.selected = 0
			a.refreshLayout()
			return a, tea.Batch(tick, loadSnapshot(a.currentFilter()))
		}
		a.selected = clamp(a.selected, 0, max(len(a.tasks)-1, 0))
		a.syncKanbanSelection()
		a.refreshLayout()
		if cmd := a.syncTaskDetailFromSnapshot(); cmd != nil {
			tick = tea.Batch(tick, cmd)
		}
		if a.assistant.open {
			tick = tea.Batch(tick, loadChat(store.AssistantChat))
		}
		return a, tick

	case refreshTickMsg:
		next, cmd := a.updateRefreshTick()
		if _, busy := a.assistant.pendingReply(); busy && a.assistant.open {
			// A replying agent's activity line comes from its log.
			cmd = tea.Batch(cmd, loadChat(store.AssistantChat))
		}
		return next, cmd
	case dataVersionMsg:
		return a.updateDataVersion(msg)

	case timerTickMsg:
		if len(a.running) == 0 {
			a.timerTicking = false
			return a, nil
		}
		a.refreshDetail()
		if a.taskDetail.open {
			a.refreshTaskDetailContent()
		}
		return a, timerTick()

	case actionDoneMsg:
		a.pushUndo(msg.undo)
		expire := a.showToast(msg.message)
		a.toastUndo = msg.undo.Kind != ""
		if msg.err != "" {
			a.errorAfterLoad = msg.err
		}
		return a, tea.Batch(expire, loadSnapshot(a.currentFilter()))

	case undoDoneMsg:
		expire := a.showToast(msg.message)
		return a, tea.Batch(expire, loadSnapshot(a.currentFilter()))

	case savedMsg:
		a.screen = screenNormal
		a.form.reset()
		text := "✓ Saved " + msg.title
		switch {
		case msg.agentErr != nil:
			a.errorAfterLoad = "Saved, but " + msg.agent + " didn't start: " + msg.agentErr.Error()
		case msg.queued:
			text += " · ◇ " + msg.agent + " starts when you start the task (" + sessionLabel(msg.session) + ")"
		case msg.agent != "":
			text += " · ▶ " + msg.agent + " is working on it (" + sessionLabel(msg.session) + ")"
		}
		expire := a.showToast(text)
		return a, tea.Batch(expire, loadSnapshot(a.currentFilter()))

	case tagSavedMsg:
		if strings.EqualFold(a.tagFilter, msg.oldName) {
			a.tagFilter = msg.newName
		}
		cmd := a.showToast(msg.message)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case projectSavedMsg:
		a.pendingProjectID = msg.selectID
		if msg.selectID == 0 {
			// A deleted project: go back to Home.
			a.project, a.selected = sidebarHome, 0
		}
		cmd := a.showToast(msg.message)
		return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))

	case reportMsg:
		if msg.period == a.report.period {
			a.report.rows = msg.rows
			a.report.selected = clamp(a.report.selected, 0, max(len(msg.rows)-1, 0))
		}
		return a, nil

	case toastExpiredMsg:
		if msg.id == a.toastID {
			a.toast = ""
		}
		return a, nil
	}

	// The assistant opens from anywhere and, while open, gets every key.
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case k.String() == "ctrl+c" && a.assistant.open:
			return a, tea.Quit
		case key.Matches(k, a.keys.Assistant):
			return a.toggleAssistant()
		case a.assistant.open:
			return a.updateAssistantKey(k)
		}
	}
	if a.assistant.open {
		switch m := msg.(type) {
		case tea.PasteMsg:
			return a.updateAssistantPaste(m)
		case tea.MouseMsg:
			return a.updateAssistantMouse(m)
		}
	}
	if paste, ok := msg.(tea.PasteMsg); ok && a.taskDetail.open && a.taskDetail.typing && a.screen != screenForm {
		return a.updateChatPaste(paste)
	}
	if a.screen == screenForm {
		return a.updateForm(msg)
	}
	if a.settings.open {
		return a.updateProjectSettings(msg)
	}
	if a.agentCfg.open {
		return a.updateAgentSettings(msg)
	}
	if a.files.open {
		return a.updateFiles(msg)
	}
	if mouseMsg, ok := msg.(tea.MouseMsg); ok {
		if a.overlayOpen() {
			return a, nil
		}
		if a.taskDetail.open {
			return a.updateTaskDetailMouse(mouseMsg)
		}
		if a.kanban.open {
			return a.updateKanbanMouse(mouseMsg)
		}
		if click, ok := mouseMsg.(tea.MouseClickMsg); ok && click.Button == tea.MouseLeft && a.isHome() {
			if a.homeKanbanHitTest(click.X, click.Y) {
				return a.openKanban(0)
			}
			if idx, hit := a.homeRunningHitTest(click.X, click.Y); hit {
				a.selected = idx
				a.focus = paneList
				return a.openTaskDetail(a.active[idx])
			}
		}
		return a, nil
	}
	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		return a.updateNormal(keyMsg)
	}
	return a, nil
}

// updateRefreshTick rereads what the open screen shows from the database.
func (a App) updateRefreshTick() (tea.Model, tea.Cmd) {
	if a.logView.open {
		// The log grows while the agent works; reread it each tick.
		return a, tea.Batch(checkDataVersion(), loadLog(a.logView.run))
	}
	if a.taskDetail.open {
		cmds := []tea.Cmd{checkDataVersion()}
		if a.taskDetail.task.AgentRun != nil {
			cmds = append(cmds, loadTaskDetailLog(*a.taskDetail.task.AgentRun))
		}
		// A replying agent's activity line comes from its log.
		if _, busy := a.taskDetail.chatPendingReply(); busy && a.taskDetail.chatOpen {
			cmds = append(cmds, loadChat(a.taskDetail.taskID))
		}
		return a, tea.Batch(cmds...)
	}
	return a, checkDataVersion()
}

func (a App) overlayOpen() bool {
	return a.confirmText != "" || a.helpOpen || a.report.open || a.logView.open ||
		a.picker.open || a.agentDialog.open || a.agentCfg.open || a.updateVisible() ||
		a.projectEdit != projectEditNone || a.filtering || a.kanban.filtering
}

func (a App) updateNormal(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Text inputs come first so typing "q" doesn't quit; ctrl+c always does.
	switch {
	case msg.String() == "ctrl+c":
		return a, tea.Quit
	case a.updateVisible():
		return a.updateUpdateDialog(msg)
	case a.projectEdit != projectEditNone:
		return a.updateProjectInput(msg)
	case a.filtering:
		return a.updateFilter(msg)
	case a.kanban.open && a.kanban.filtering:
		return a.updateKanbanFilter(msg)
	case a.picker.open:
		return a.updatePicker(msg)
	case a.agentDialog.open:
		return a.updateAgentDialog(msg)
	case a.taskDetail.open && a.taskDetail.typing && a.screen != screenForm && !a.overlayOpen():
		return a.updateChatInput(msg)
	}

	switch {
	case key.Matches(msg, a.keys.Quit):
		return a, tea.Quit
	case a.confirmText != "":
		return a.updateConfirm(msg)
	case a.helpOpen:
		if key.Matches(msg, a.keys.Help, a.keys.Clear) {
			a.helpOpen = false
		}
		return a, nil
	case a.report.open:
		return a.updateReport(msg)
	case a.logView.open:
		return a.updateLogViewer(msg)
	}

	if a.taskDetail.open {
		return a.updateTaskDetailKey(msg)
	}

	if a.kanban.open {
		return a.updateKanbanKey(msg)
	}

	if a.isAgents() && a.focus == paneList {
		return a.updateAgents(msg)
	}

	switch {
	case msg.String() == "K":
		var pid int64
		if project, ok := a.selectedProject(); ok && a.tagFilter == "" {
			pid = project.ID
		}
		return a.openKanban(pid)
	case a.isAgents() && a.isTaskKey(msg):
		return a, nil
	case a.selectedTask() == nil && a.isTaskKey(msg):
		// Say why nothing happens rather than ignoring the key.
		a.errorText = "No task selected: this list is empty. Pick a project with tasks, or press a to add one"
		if a.isHome() {
			a.errorText = "Nothing is running. Pick a project to work on its tasks, or press a to add one"
		}
		return a, nil
	case key.Matches(msg, a.keys.Help):
		a.helpOpen = true
		return a, nil
	case msg.String() == "U" && a.upd.release != nil:
		a.upd.open = true
		return a, nil
	case key.Matches(msg, a.keys.NextPane):
		if a.isAgents() {
			a.focus = paneList
			return a, nil
		}
		a.focus = focusPane((int(a.focus) + 1) % 3)
		a.refreshDetail()
		return a, nil
	case key.Matches(msg, a.keys.PrevPane):
		if a.isAgents() {
			a.focus = paneList
			return a, nil
		}
		a.focus = focusPane((int(a.focus) + 2) % 3)
		a.refreshDetail()
		return a, nil
	case key.Matches(msg, a.keys.ViewAll):
		return a.setView(tabAll)
	case key.Matches(msg, a.keys.ViewToday):
		return a.setView(tabToday)
	case key.Matches(msg, a.keys.ViewNext):
		return a.setView(tabUpcoming)
	case msg.String() == "4":
		return a.setView(tabDone)
	case key.Matches(msg, a.keys.Filter):
		a.filtering, a.filterTag = true, false
		a.filter.SetValue(a.query)
		a.filter.Focus()
		return a, textinput.Blink
	case key.Matches(msg, a.keys.TagFilter):
		a.filtering, a.filterTag = true, true
		a.filter.SetValue(a.tagFilter)
		a.filter.Focus()
		return a, textinput.Blink
	case key.Matches(msg, a.keys.Sort):
		return a.cycleSort()
	case key.Matches(msg, a.keys.Timer):
		return a.toggleTimer()
	case key.Matches(msg, a.keys.Report):
		return a.openReport()
	case key.Matches(msg, a.keys.Agent):
		return a.openAgentDialog()
	case key.Matches(msg, a.keys.AgentLog):
		return a.openLogViewer()
	case key.Matches(msg, a.keys.Files):
		return a.openFiles()
	case key.Matches(msg, a.keys.HideDone):
		a.hideDone = !a.hideDone
		return a, loadSnapshot(a.currentFilter())
	case key.Matches(msg, a.keys.Add):
		a.screen = screenForm
		a.form.loadNew(a.activeProjectName(), a.projects)
		a.form.setSize(a.formWidth(), a.height)
		return a, nil
	case a.focus == paneSidebar && a.sidebarTag < 0 && key.Matches(msg, a.keys.Edit):
		return a.openProjectSettings()
	case key.Matches(msg, a.keys.Edit):
		if task := a.selectedTask(); task != nil {
			a.screen = screenForm
			a.form.load(*task, a.projects)
			a.form.setSize(a.formWidth(), a.height)
		}
		return a, nil
	case a.focus == paneSidebar && key.Matches(msg, a.keys.ToggleTags):
		a.showTags = !a.showTags
		if !a.showTags {
			a.sidebarTag = -1
		}
		return a, nil
	case a.focus == paneSidebar && key.Matches(msg, a.keys.NewProject):
		return a.openNewProject()
	case a.focus == paneSidebar && a.sidebarTag >= 0 && key.Matches(msg, a.keys.RenameProject):
		return a.startTagRename()
	case a.focus == paneSidebar && a.sidebarTag >= 0 && key.Matches(msg, a.keys.Delete):
		return a.confirmDeleteTag()
	case a.focus == paneSidebar && a.sidebarTag >= 0 && key.Matches(msg, a.keys.Enter):
		return a.toggleSidebarTagFilter()
	case a.focus == paneSidebar && a.sidebarTag < 0 && a.project == sidebarAgents && key.Matches(msg, a.keys.Enter):
		a.focus = paneList
		if a.tagFilter != "" || a.query != "" {
			a.tagFilter, a.query = "", ""
			return a, loadSnapshot(a.currentFilter())
		}
		return a, nil
	case a.focus == paneSidebar && key.Matches(msg, a.keys.RenameProject):
		return a.startProjectEdit(projectEditRename)
	case a.focus == paneSidebar && key.Matches(msg, a.keys.Delete):
		return a.confirmDeleteProject()
	case key.Matches(msg, a.keys.Toggle, a.keys.Space):
		return a.toggleSelected()
	case key.Matches(msg, a.keys.Delete):
		return a.confirmDelete()
	case key.Matches(msg, a.keys.Priority):
		return a.cyclePriority()
	case key.Matches(msg, a.keys.Move):
		return a.openPicker()
	case key.Matches(msg, a.keys.Undo):
		return a.undo()
	case msg.String() == "c" && a.focus != paneSidebar && a.selectedTask() != nil:
		// Talk with an agent about the task, in its details screen.
		opened, cmd := a.openTaskDetail(*a.selectedTask())
		chat, chatCmd := opened.(App).openChat()
		return chat, tea.Batch(cmd, chatCmd)
	case key.Matches(msg, a.keys.Enter):
		if a.isHome() && a.focus != paneSidebar {
			if task := a.selectedTask(); task != nil {
				return a.openTaskDetail(*task)
			}
			return a, nil
		}
		// Home has no detail pane unless asked for, at any width.
		if a.width < 100 || a.isHome() {
			a.detailPinned = !a.detailPinned
		}
		if a.detailPinned {
			a.focus = paneDetail
		} else if a.focus == paneDetail {
			a.focus = paneList
		}
		a.refreshDetail()
		return a, nil
	}

	return a.updateNavigation(msg)
}

func (a App) updateNavigation(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, a.keys.Up):
		if a.focus == paneSidebar {
			// The cursor runs from the projects straight into the tags.
			if a.sidebarTag >= 0 {
				a.sidebarTag--
				return a, nil
			}
			// Home and Agents sit above the projects.
			a.project = clamp(a.project-1, sidebarHome, len(a.projects)-1)
			a.selected = 0
			return a, loadSnapshot(a.currentFilter())
		}
		if a.focus == paneDetail {
			a.viewport.ScrollUp(1)
			return a, nil
		}
		a.moveSelection(-1)
	case key.Matches(msg, a.keys.Down):
		if a.focus == paneSidebar {
			if a.sidebarTag >= 0 || (a.showTags && a.project >= len(a.projects)-1) {
				a.sidebarTag = min(a.sidebarTag+1, len(a.tags)-1)
				return a, nil
			}
			a.project = clamp(a.project+1, sidebarHome, len(a.projects)-1)
			a.selected = 0
			return a, loadSnapshot(a.currentFilter())
		}
		if a.focus == paneDetail {
			a.viewport.ScrollDown(1)
			return a, nil
		}
		a.moveSelection(1)
	case key.Matches(msg, a.keys.Top):
		a.selected = 0
	case key.Matches(msg, a.keys.Bottom):
		a.selected = max(len(a.tasks)-1, 0)
	default:
		return a, nil
	}
	a.refreshDetail()
	return a, nil
}

func (a App) updateFilter(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, a.keys.Clear):
		a.filtering = false
		a.filter.Blur()
		if a.filterTag {
			a.tagFilter = ""
		} else {
			a.query = ""
		}
		return a, loadSnapshot(a.currentFilter())
	case msg.String() == "enter":
		a.filtering = false
		a.filter.Blur()
		if a.filterTag {
			a.tagFilter = strings.TrimSpace(strings.TrimPrefix(a.filter.Value(), "#"))
		} else {
			a.query = strings.TrimSpace(a.filter.Value())
		}
		a.selected = 0
		return a, loadSnapshot(a.currentFilter())
	}
	var cmd tea.Cmd
	a.filter, cmd = a.filter.Update(msg)
	value := strings.TrimSpace(a.filter.Value())
	if a.filterTag {
		a.tagFilter = strings.TrimPrefix(value, "#")
	} else {
		a.query = value
	}
	a.selected = 0
	return a, tea.Batch(cmd, loadSnapshot(a.currentFilter()))
}

func (a App) updateConfirm(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key.Matches(msg, a.keys.ConfirmYes) {
		if a.confirmProjectID != 0 {
			return a.deleteProjectConfirmed()
		}
		if a.confirmTagID != 0 {
			return a.deleteTagConfirmed()
		}
		return a.deleteConfirmed()
	}
	if key.Matches(msg, a.keys.ConfirmNo, a.keys.Clear) {
		a.confirmText = ""
		a.confirmProjectID = 0
		a.confirmTagID = 0
	}
	return a, nil
}

func (a App) setView(view viewTab) (tea.Model, tea.Cmd) {
	a.view, a.selected = view, 0
	a.refreshDetail()
	return a, loadSnapshot(a.currentFilter())
}

func (a App) cycleSort() (tea.Model, tea.Cmd) {
	sortOrder := []store.Sort{store.SortDue, store.SortPriority, store.SortCreated, store.SortTitle}
	a.sort = sortOrder[(indexSort(sortOrder, a.sort)+1)%len(sortOrder)]
	a.selected = 0
	return a, loadSnapshot(a.currentFilter())
}

func indexSort(values []store.Sort, target store.Sort) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return 0
}

// isTaskKey reports whether msg is a shortcut that acts on the selected
// task. In the sidebar, e and d act on projects and tags instead.
func (a App) isTaskKey(msg tea.KeyPressMsg) bool {
	if a.focus == paneSidebar && key.Matches(msg, a.keys.Edit, a.keys.Delete) {
		return false
	}
	return key.Matches(msg, a.keys.Edit, a.keys.Toggle, a.keys.Space, a.keys.Delete, a.keys.Priority,
		a.keys.Move, a.keys.Timer, a.keys.Agent, a.keys.AgentLog, a.keys.Files)
}

func (a App) selectedTask() *model.Task {
	if a.taskDetail.open {
		task := a.taskDetail.task
		return &task
	}
	if a.kanban.open {
		return a.kanbanSelectedTask()
	}
	if a.selected < 0 || a.selected >= len(a.tasks) {
		return nil
	}
	task := a.tasks[a.selected]
	return &task
}

func (a *App) moveSelection(delta int) {
	a.selected = clamp(a.selected+delta, 0, max(len(a.tasks)-1, 0))
}

// activeProjectName is the project picked in the sidebar, or "" on Home.
func (a App) activeProjectName() string {
	if a.project >= 0 && a.project < len(a.projects) {
		return a.projects[a.project].Name
	}
	return ""
}

func (a *App) pushUndo(action UndoAction) {
	if action.Kind == "" {
		return
	}
	a.undoStack = append(a.undoStack, action)
	if len(a.undoStack) > undoCapacity {
		a.undoStack = a.undoStack[1:]
	}
}

func (a *App) showToast(message string) tea.Cmd {
	a.errorText = ""
	a.toast = message
	a.toastUndo = false
	a.toastID++
	id := a.toastID
	return tea.Tick(toastDuration, func(time.Time) tea.Msg {
		return toastExpiredMsg{id}
	})
}

func (a App) toggleSelected() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	target := model.StatusDone
	if task.Status == model.StatusDone {
		target = model.StatusTodo
	}
	id, before, message := task.ID, task.Clone(), statusVerb(task.Status)
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.SetStatus(ctx, id, target); err != nil {
			return errorMsg{err}
		}
		return actionDoneMsg{message: "✓ " + message, undo: UndoAction{Kind: "toggle", Before: before, Label: before.Title}}
	}
}

// toggleTimer starts timing the selected task, or stops the timer if it is
// already running on that task. Other tasks' timers keep running, so
// several tasks can be worked on in parallel.
func (a App) toggleTimer() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	if task.Status == model.StatusDone {
		return a, a.showToast("Reopen the task to track time on it")
	}
	id, title := task.ID, titleLine(task.Title, 40)
	if run := a.runningTimerFor(id); run != nil {
		elapsed := run.entry.Duration(time.Now())
		return a, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			// Stopping the task stops its agent too; starting it again
			// resumes the agent.
			name, err := agent.StopTask(ctx, currentStore, id, stopAgentRun)
			message := "■ Stopped “" + title + "” after " + formatDuration(elapsed)
			switch {
			case err != nil && name != "":
				return actionDoneMsg{message: message, err: "Stopped, but " + name + " didn't stop: " + err.Error()}
			case err != nil:
				return errorMsg{err}
			case name != "":
				message += " · stopped " + name
			}
			return actionDoneMsg{message: message}
		}
	}
	dbPath, session := a.dbPath, a.projectSession(task.ProjectID)
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Starting the task hands it to the agent queued on it, or resumes
		// the agent that was stopped with it.
		name, resumed, err := agent.StartTask(ctx, currentStore, dbPath, id, startAgentRun, resumeAgentRun)
		if err != nil && name == "" {
			return errorMsg{err}
		}
		message := "▶ Started “" + title + "”"
		switch {
		case err != nil:
			return actionDoneMsg{message: message, err: "Started, but " + name + " didn't start: " + err.Error()}
		case resumed:
			message += " · " + name + " is resuming where it left off"
		case name != "":
			message += " · " + name + " is working on it (" + sessionLabel(session) + ")"
		}
		return actionDoneMsg{message: message}
	}
}

func (a App) confirmDelete() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	a.confirmText = fmt.Sprintf("Delete “%s”?  y yes  n no", titleLine(task.Title, 42))
	return a, nil
}

func (a App) deleteConfirmed() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	id, before := task.ID, task.Clone()
	a.confirmText = ""
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.DeleteTask(ctx, id); err != nil {
			return errorMsg{err}
		}
		return actionDoneMsg{message: "✓ Deleted", undo: UndoAction{Kind: "delete", Before: before, Label: before.Title}}
	}
}

func (a App) cyclePriority() (tea.Model, tea.Cmd) {
	task := a.selectedTask()
	if task == nil {
		return a, nil
	}
	next := model.Priority((int(task.Priority) + 1) % 4)
	id, before := task.ID, task.Clone()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.SetPriority(ctx, id, next); err != nil {
			return errorMsg{err}
		}
		return actionDoneMsg{message: "✓ Priority " + priorityMarker(next), undo: UndoAction{Kind: "priority", Before: before, Label: before.Title}}
	}
}

// moveTaskTo moves task into target, recording an undo step.
func (a App) moveTaskTo(task model.Task, target model.Project) (tea.Model, tea.Cmd) {
	if task.ProjectID == target.ID {
		return a, nil
	}
	id, before := task.ID, task.Clone()
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.MoveTask(ctx, id, target.ID); err != nil {
			return errorMsg{err}
		}
		return actionDoneMsg{message: "✓ Moved to " + target.Name, undo: UndoAction{Kind: "move", Before: before, Label: before.Title}}
	}
}

func (a App) undo() (tea.Model, tea.Cmd) {
	if len(a.undoStack) == 0 {
		a.showToast("Nothing to undo")
		return a, nil
	}
	action := a.undoStack[len(a.undoStack)-1]
	a.undoStack = a.undoStack[:len(a.undoStack)-1]
	return a, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := currentStore.RestoreTask(ctx, action.Before); err != nil {
			return errorMsg{err}
		}
		return undoDoneMsg{message: "✓ Undid " + action.Kind}
	}
}

func (a App) formWidth() int {
	return clamp(min(a.width-6, 70), 40, 70)
}

func (a App) paneGeometry() (sidebarWidth, listWidth, detailWidth, paneHeight int) {
	paneHeight = max(a.height-3-2*a.verticalMargin(), 5)
	showSidebar := a.width >= 70
	showDetail := a.width >= 100 || a.detailPinned
	if a.isHome() {
		// Home takes the whole width; the sidebar and the detail pane only
		// show while they have the focus (tab), or the detail is pinned
		// (enter).
		showSidebar = showSidebar && a.focus == paneSidebar
		showDetail = a.detailPinned || (showDetail && a.focus == paneDetail)
	} else if a.isAgents() {
		// Agents keeps the sidebar visible when space allows and has no task
		// detail pane.
		showDetail = false
	}
	contentWidth := a.contentWidth()
	// Panes keep the mockup's proportions (about 19% / 49% / 32%) so the
	// list doesn't stretch on wide terminals.
	if showSidebar {
		sidebarWidth = 24
		if showDetail {
			sidebarWidth = clamp(contentWidth*19/100, 24, 36)
		}
	}
	if showDetail {
		detailWidth = clamp(contentWidth*32/100, 42, 64)
	}
	gaps := 0
	paneCount := 1
	if showSidebar {
		paneCount++
	}
	if showDetail {
		paneCount++
	}
	if paneCount > 1 {
		gaps = paneCount - 1
	}
	listWidth = max(contentWidth-sidebarWidth-detailWidth-gaps, 12)
	return sidebarWidth, listWidth, detailWidth, paneHeight
}

func (a App) horizontalMargin() int {
	switch {
	case a.width >= 100:
		return 2
	case a.width >= 80:
		return 1
	default:
		return 0
	}
}

// verticalMargin adds breathing room above the header and below the key
// hints when the terminal is tall enough, matching the mockup layout.
func (a App) verticalMargin() int {
	if a.height >= 30 {
		return 1
	}
	return 0
}

func (a App) contentWidth() int {
	return max(a.width-2*a.horizontalMargin(), 20)
}

func (a App) frame(block string) string {
	margin := a.horizontalMargin()
	pad := strings.Repeat(" ", margin)
	lines := strings.Split(block, "\n")
	for i := range lines {
		lines[i] = padRight(pad+lines[i], a.width)
	}
	if vertical := a.verticalMargin(); vertical > 0 {
		blank := strings.Repeat(" ", max(a.width, 0))
		lines = append([]string{blank}, append(lines, blank)...)
	}
	return strings.Join(lines, "\n")
}

func (a *App) refreshLayout() {
	_, listWidth, _, _ := a.paneGeometry()
	a.filter.SetWidth(max(listWidth-10, 8))
	a.helpModel.SetWidth(max(a.width-2, 10))
	a.form.setSize(a.formWidth(), a.height)
	a.refreshDetail()
}

func (a *App) refreshDetail() {
	task := a.selectedTask()
	if task == nil {
		a.viewport.SetContent(mutedStyle.Render("No task selected"))
	} else {
		a.viewport.SetContent(detailContent(*task, a.detailWidth(), time.Now()))
	}
	_, _, detailWidth, paneHeight := a.paneGeometry()
	if detailWidth == 0 {
		detailWidth = min(max(a.width-8, 20), 80)
	}
	a.viewport.SetWidth(max(detailWidth-4, 10))
	innerHeight := paneHeight - 2
	a.viewport.SetHeight(max(innerHeight-1, 1))
}

func (a App) detailWidth() int {
	_, _, width, _ := a.paneGeometry()
	if width == 0 {
		return min(max(a.width-8, 20), 80)
	}
	return width - 4
}

func (a App) View() tea.View {
	view := a.normalView()
	if a.taskDetail.open {
		view = a.taskDetailScreen()
	} else if a.kanban.open {
		view = a.kanbanScreen()
	}
	if a.screen == screenForm {
		view = a.formOverlay()
		if a.calendar.open {
			view = a.placeOver(view, a.calendarView())
		}
		if a.form.skillPick.open {
			view = a.placeOver(view, a.form.skillPick.view(a, "Skills for the agent", firstNonEmpty(a.form.title.Value(), "New task")))
		}
	} else if a.confirmText != "" {
		view = a.overlay(confirmDialog(a.confirmText, a.width))
	} else if a.settings.browser.open {
		view = a.overlay(a.folderBrowserView())
	} else if a.settings.open {
		view = a.overlay(a.projectSettingsView())
	} else if a.agentCfg.open {
		view = a.overlay(a.agentSettingsView())
	} else if a.updateVisible() {
		view = a.overlay(a.updateDialogView())
	} else if a.agentDialog.open {
		view = a.overlay(a.agentDialogView())
	} else if a.picker.open {
		view = a.overlay(a.pickerView())
	} else if a.helpOpen {
		view = a.helpScreen()
	} else if a.report.open {
		view = a.reportScreen()
	} else if a.logView.open {
		view = a.logScreen()
	} else if a.files.open {
		view = a.filesView()
	}
	if a.assistant.open {
		view = a.overAssistant(view)
	}
	if !terminalBackground {
		view = paint(view, colorPalette.Background)
	}
	v := tea.NewView(view)
	if !noColor() && !terminalBackground {
		// Also set the terminal's own background so window padding matches.
		v.BackgroundColor = c(colorPalette.Background)
	}
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.WindowTitle = AppName
	return v
}

func (a App) normalView() string {
	parts := []string{a.headerView(), a.paneView(), a.statusView()}
	if !a.helpOpen {
		parts = append(parts, a.helpView())
	}
	return a.frame(strings.Join(parts, "\n"))
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ = errors.New
