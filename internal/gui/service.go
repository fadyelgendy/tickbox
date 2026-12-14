// Package gui is the desktop version of tickbox: a Wails window whose
// frontend (internal/gui/frontend) calls the Service methods below. It
// shares the database, the agent runner and the MCP server with the
// terminal program.
package gui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/alert"
	"github.com/fadyelgendy/tickbox/internal/dateparse"
	"github.com/fadyelgendy/tickbox/internal/logsyntax"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/openfile"
	"github.com/fadyelgendy/tickbox/internal/store"
)

const (
	undoCapacity = 25
	logTailBytes = 512 * 1024
	callTimeout  = 3 * time.Second
)

// Hooks into the agent package, replaced in tests so no real agent runs.
var (
	startAgentRun  = agent.Start
	stopAgentRun   = agent.Stop
	resumeAgentRun = agent.Resume
	reapAgentRuns  = agent.ReapStale
	agentInstalled = func(k agent.Kind) bool { return k.Installed() }
	agentPath      = func(k agent.Kind) string { return k.Path() }
	openURL        = openfile.OpenURL
)

// Service is everything the frontend can ask of tickbox. Methods return
// the message to show the user, or an error whose text is shown instead.
type Service struct {
	db      *store.Store
	dbPath  string
	version string
	updates updates

	mu   sync.Mutex
	undo []undoStep
	// notify tells the frontend another process changed the database.
	notify func()
	// done spots finished work; notifyDone, when sound is on, tells the
	// frontend to play the alert.
	done       alert.Watcher
	notifyDone func()
	// osNotify, when set, shows an OS notification for finished work; the
	// frontend's toggle turns it on and off through SetNotifications.
	osNotify      func(title, body string) bool
	notifications atomic.Bool
	// questions spots agents that start waiting for the user.
	questions alert.QuestionWatcher
}

type undoStep struct {
	kind   string
	before model.Task
}

func NewService(db *store.Store, dbPath, version string) *Service {
	s := &Service{db: db, dbPath: dbPath, version: version}
	s.notifications.Store(alert.NotifyEnabled())
	return s
}

// checkDone tells the frontend to play the alert, and shows an OS
// notification, if a task was done or an agent finished since the last
// check.
func (s *Service) checkDone(c context.Context) {
	s.checkQuestions(c)
	n := s.done.CheckCount(c, s.db)
	if n == 0 {
		return
	}
	if s.notifyDone != nil {
		s.notifyDone()
	}
	if s.osNotify != nil && s.notifications.Load() {
		s.osNotify(alert.Message(c, s.db, n))
	}
}

// checkQuestions rings and shows an OS notification when an agent starts
// waiting for the user to answer a question or approve an action.
func (s *Service) checkQuestions(c context.Context) {
	list := s.questions.Check(c, s.db)
	if len(list) == 0 {
		return
	}
	if s.notifyDone != nil {
		s.notifyDone()
	}
	if s.osNotify != nil && s.notifications.Load() {
		s.osNotify(alert.QuestionMessage(list))
	}
}

// SetNotifications turns the OS notifications for finished work on or off.
// TICKBOX_NOTIFY=off keeps them off whatever the frontend asks.
func (s *Service) SetNotifications(on bool) {
	s.notifications.Store(on && alert.NotifyEnabled())
}

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), callTimeout)
}

// Query selects the tasks to list, like the TUI's sidebar and views.
type Query struct {
	ProjectID   int64  `json:"projectId"` // 0: Home, which lists the running tasks, unless Tag or AllProjects is set
	Tag         string `json:"tag"`       // filter by tag across every project
	View        string `json:"view"`      // all, today, upcoming, done
	Search      string `json:"search"`
	HideDone    bool   `json:"hideDone"`
	Sort        string `json:"sort"`        // due, priority, created, title
	AllProjects bool   `json:"allProjects"` // true on the Kanban board: list tasks across all projects (or ProjectID when set)
}

type Stats struct {
	Total    int `json:"total"`
	Open     int `json:"open"`
	Done     int `json:"done"`
	Overdue  int `json:"overdue"`
	DueToday int `json:"dueToday"`
	Upcoming int `json:"upcoming"`
	// DoneToday counts tasks finished today.
	DoneToday int `json:"doneToday"`
}

// ChartDay is one day on Home's activity charts.
type ChartDay struct {
	Date    string `json:"date"` // local date, YYYY-MM-DD
	Done    int    `json:"done"`
	Created int    `json:"created"`
	Tracked int64  `json:"tracked"` // seconds
}

// Charts is what Home's charts show: the last two weeks, oldest first,
// and the open tasks by priority, none to high.
type Charts struct {
	Days           []ChartDay `json:"days"`
	OpenByPriority []int      `json:"openByPriority"`
}

// Running is a timer that is running. Several tasks can be timed at once.
type Running struct {
	TaskID    int64     `json:"taskId"`
	Title     string    `json:"title"`
	StartedAt time.Time `json:"startedAt"`
}

type AgentKind struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Binary       string              `json:"binary"`
	Description  string              `json:"description"`
	InstallURL   string              `json:"installUrl"`
	Installed    bool                `json:"installed"`
	Path         string              `json:"path,omitempty"`
	DetectedPath string              `json:"detectedPath,omitempty"`
	Settings     model.AgentSettings `json:"settings"`
}

// AgentSettingsInput holds per-agent settings submitted from the Agents screen.
type AgentSettingsInput struct {
	AgentID      string `json:"agentId"`
	Enabled      bool   `json:"enabled"`
	BinaryPath   string `json:"binaryPath"`
	Model        string `json:"model"`
	Effort       string `json:"effort"`
	ExtraArgs    string `json:"extraArgs"`
	Instructions string `json:"instructions"`
}

// Snapshot is everything the window shows, loaded in one call.
type Snapshot struct {
	Projects  []model.Project `json:"projects"`
	Tags      []model.Tag     `json:"tags"`
	Tasks     []model.Task    `json:"tasks"`
	ProjectID int64           `json:"projectId"` // the project listed, 0 on Home or with a tag filter
	Stats     Stats           `json:"stats"`
	Charts    Charts          `json:"charts"`  // only filled on Home
	Running   []Running       `json:"running"` // oldest first
	Active    []model.Task    `json:"active"`  // tasks being worked on, in any project
	Agents    []AgentKind     `json:"agents"`
	Version   string          `json:"version"`
	DBPath    string          `json:"dbPath"`
}

func (s *Service) Snapshot(q Query) (Snapshot, error) {
	c, cancel := ctx()
	defer cancel()
	// Runs whose runner died (a crash or reboot) are marked failed.
	_, _ = reapAgentRuns(c, s.db)
	snap := Snapshot{Version: s.version, DBPath: s.dbPath}
	var err error
	if snap.Projects, err = s.db.Projects(c); err != nil {
		return snap, err
	}
	filter := store.TaskFilter{
		View:     store.View(orDefault(q.View, string(store.ViewAll))),
		Query:    strings.TrimSpace(q.Search),
		Tag:      q.Tag,
		HideDone: q.HideDone,
		Sort:     store.Sort(orDefault(q.Sort, string(store.SortDue))),
	}
	home := !q.AllProjects && q.Tag == "" && !hasProject(snap.Projects, q.ProjectID)
	if !home && hasProject(snap.Projects, q.ProjectID) && (q.AllProjects || q.Tag == "") {
		snap.ProjectID = q.ProjectID
		id := snap.ProjectID
		filter.ProjectID = &id
	}
	if !home {
		if snap.Tasks, err = s.db.Tasks(c, filter); err != nil {
			return snap, err
		}
	}
	if snap.Tags, err = s.db.Tags(c); err != nil {
		return snap, err
	}
	st, err := store.Counters(c, s.db)
	if err != nil {
		return snap, err
	}
	snap.Stats = Stats{st.Total, st.Open, st.Done, st.Overdue, st.DueToday, st.Upcoming, st.DoneToday}
	if snap.Running, err = s.running(c); err != nil {
		return snap, err
	}
	if snap.Active, err = s.db.RunningTasks(c); err != nil {
		return snap, err
	}
	if snap.Active == nil {
		snap.Active = []model.Task{}
	}
	snap.Charts = Charts{Days: []ChartDay{}, OpenByPriority: []int{}}
	if home {
		// Home lists the running tasks, so they can be selected and acted on.
		snap.Tasks = snap.Active
		charts, err := s.db.HomeCharts(c, time.Now())
		if err != nil {
			return snap, err
		}
		for _, d := range charts.Days {
			snap.Charts.Days = append(snap.Charts.Days, ChartDay{Date: d.Date.Format("2006-01-02"), Done: d.Done, Created: d.Created, Tracked: d.Tracked})
		}
		snap.Charts.OpenByPriority = charts.OpenByPriority[:]
	}
	allSettings, err := s.db.AllAgentSettings(c)
	if err != nil {
		return snap, err
	}
	for _, kind := range agent.Kinds {
		cfg, ok := allSettings[kind.ID]
		if !ok {
			cfg = model.DefaultAgentSettings(kind.ID)
		}
		detectedInstalled := agentInstalled(kind)
		detectedPath := ""
		if detectedInstalled {
			detectedPath = agentPath(kind)
		}
		installed := detectedInstalled
		path := detectedPath
		if cfg.BinaryPath != "" {
			path = kind.ResolvePath(cfg.BinaryPath)
			installed = path != ""
		}
		snap.Agents = append(snap.Agents, AgentKind{
			ID:           kind.ID,
			Name:         kind.Name,
			Binary:       kind.Binary,
			Description:  kind.Description,
			InstallURL:   kind.InstallURL,
			Installed:    installed,
			Path:         path,
			DetectedPath: detectedPath,
			Settings:     cfg,
		})
	}
	if snap.Tasks == nil {
		snap.Tasks = []model.Task{}
	}
	return snap, nil
}

// Task returns one task with all of its details (tags, subtasks,
// attachments, time entries and latest agent run), regardless of which
// list or view is currently shown.
func (s *Service) Task(id int64) (model.Task, error) {
	c, cancel := ctx()
	defer cancel()
	_, _ = reapAgentRuns(c, s.db)
	return s.db.Task(c, id)
}

func (s *Service) running(c context.Context) ([]Running, error) {
	entries, err := s.db.RunningEntries(c)
	if err != nil {
		return nil, err
	}
	out := []Running{}
	for _, entry := range entries {
		task, err := s.db.Task(c, entry.TaskID)
		if err != nil {
			return nil, err
		}
		out = append(out, Running{TaskID: task.ID, Title: task.Title, StartedAt: entry.StartedAt})
	}
	return out, nil
}

func hasProject(projects []model.Project, id int64) bool {
	for _, p := range projects {
		if p.ID == id {
			return true
		}
	}
	return false
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// Due is how a typed due date reads back: Text is a preview such as
// "Dec 12, 09:00", Error explains a date that doesn't parse.
type Due struct {
	Text  string     `json:"text"`
	At    *time.Time `json:"at"`
	Error string     `json:"error"`
}

func (s *Service) ParseDue(text string) Due {
	at, err := dateparse.Parse(time.Now(), text)
	if err != nil {
		return Due{Error: err.Error()}
	}
	return Due{Text: dateparse.Preview(at), At: at}
}

// FormatDue renders a date picked in the calendar as text the due field
// accepts, as briefly as possible.
func (s *Service) FormatDue(at time.Time) string {
	return dateparse.FormatShort(time.Now(), at.Local())
}

// TaskInput is the task form. Subtasks travel in Notes as checklist lines.
type TaskInput struct {
	ID        int64  `json:"id"` // 0 for a new task
	ProjectID int64  `json:"projectId"`
	Title     string `json:"title"`
	Priority  int    `json:"priority"`
	Due       string `json:"due"`
	Tags      string `json:"tags"`
	Notes     string `json:"notes"`
	Agent     string `json:"agent"` // agent to start once saved, or ""
	// Skills are the agent skills picked for the task, by name.
	Skills []string `json:"skills"`
	Status string   `json:"status"` // optional status on create: todo, in_progress, done
}

// EditInput fills the form for an existing task.
func (s *Service) EditInput(id int64) (TaskInput, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return TaskInput{}, err
	}
	in := TaskInput{
		ID:        task.ID,
		ProjectID: task.ProjectID,
		Title:     task.Title,
		Priority:  int(task.Priority),
		Notes:     model.FormatChecklist(task.Notes, task.Subtasks),
		// The agent queued for when the task is started, if any.
		Agent:  task.PendingAgent,
		Skills: append([]string{}, task.Skills...),
	}
	if task.DueAt != nil {
		in.Due = dateparse.FormatShort(time.Now(), task.DueAt.Local())
	}
	names := make([]string, 0, len(task.Tags))
	for _, tag := range task.Tags {
		names = append(names, "#"+tag.Name)
	}
	in.Tags = strings.Join(names, " ")
	return in, nil
}

// SaveResult reports a saved task; AgentError is set when the task saved
// but the chosen agent couldn't start.
type SaveResult struct {
	TaskID     int64  `json:"taskId"`
	Message    string `json:"message"`
	AgentError string `json:"agentError"`
}

func (s *Service) SaveTask(in TaskInput) (SaveResult, error) {
	c, cancel := ctx()
	defer cancel()
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return SaveResult{}, errors.New("Give the task a title")
	}
	due, err := dateparse.Parse(time.Now(), in.Due)
	if err != nil {
		return SaveResult{}, fmt.Errorf("Due date: %w", err)
	}
	if in.Priority < int(model.PriorityNone) || in.Priority > int(model.PriorityHigh) {
		return SaveResult{}, errors.New("unknown priority")
	}
	status := model.StatusTodo
	if in.ID == 0 && in.Status != "" {
		var ok bool
		status, ok = parseStatus(in.Status)
		if !ok {
			return SaveResult{}, fmt.Errorf("unknown status %q", in.Status)
		}
	}
	if in.ProjectID == 0 {
		// Saved from Home with no project picked.
		if in.ProjectID, err = s.db.DefaultProject(c); err != nil {
			return SaveResult{}, err
		}
	}
	project, err := s.db.ProjectByID(c, in.ProjectID)
	if err != nil {
		return SaveResult{}, err
	}
	var kind agent.Kind
	if in.Agent != "" {
		if in.ID == 0 && status == model.StatusDone {
			return SaveResult{}, errors.New("Task is done; choose another column or no agent")
		}
		var ok bool
		if kind, ok = agent.Lookup(in.Agent); !ok {
			return SaveResult{}, fmt.Errorf("unknown agent %q", in.Agent)
		}
		if project.SourcePath == "" {
			return SaveResult{}, fmt.Errorf("%s has no source location for %s to work in. Set it in the project's settings, or choose no agent", project.Name, kind.Name)
		}
	}
	subtasks, notes := model.ParseChecklist(in.Notes)
	task := model.Task{
		ID:        in.ID,
		ProjectID: project.ID,
		Title:     title,
		Notes:     notes,
		Priority:  model.Priority(in.Priority),
		Status:    status,
		DueAt:     due,
		Subtasks:  subtasks,
		Skills:    model.NormalizeSkills(in.Skills),
	}
	tags := strings.Fields(in.Tags)
	assign := in.Agent != ""
	if in.ID != 0 {
		before, err := s.db.Task(c, in.ID)
		if err != nil {
			return SaveResult{}, err
		}
		if in.Agent != "" && before.AgentRun != nil && before.AgentRun.Status.Active() {
			return SaveResult{}, fmt.Errorf("%s is already working on this task", agent.Name(before.AgentRun.Agent))
		}
		switch {
		case in.Agent == before.PendingAgent:
			assign = false // still queued as it was
		case in.Agent == "" && before.PendingAgent != "":
			if err := s.db.SetPendingAgent(c, in.ID, ""); err != nil {
				return SaveResult{}, err
			}
		}
		task.Status, task.CompletedAt = before.Status, before.CompletedAt
		if err := s.db.UpdateTask(c, &task, tags); err != nil {
			return SaveResult{}, err
		}
		if err := s.db.SetTaskSkills(c, task.ID, task.Skills); err != nil {
			return SaveResult{}, err
		}
	} else if err := s.db.CreateTask(c, &task, tags); err != nil {
		return SaveResult{}, err
	}
	res := SaveResult{TaskID: task.ID, Message: "✓ Saved " + quote(title)}
	if assign {
		// The agent only works on a started task; otherwise it waits until
		// the task is started, leaving time to edit it.
		started, err := agent.Assign(c, s.db, s.dbPath, task.ID, kind.ID, startAgentRun)
		sess := sessionLabel(s.projectSession(c, task.ProjectID))
		switch {
		case err != nil:
			res.AgentError = "Saved, but " + kind.Name + " didn't start: " + err.Error()
		case started:
			res.Message += " · ▶ " + kind.Name + " is working on it (" + sess + ")"
		default:
			res.Message += " · ◇ " + kind.Name + " starts when you start the task (" + sess + ")"
		}
	}
	return res, nil
}

func quote(title string) string {
	runes := []rune(strings.Join(strings.Fields(title), " "))
	if len(runes) > 48 {
		runes = append(runes[:47], '…')
	}
	return "“" + string(runes) + "”"
}

func (s *Service) pushUndo(kind string, before model.Task) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.undo = append(s.undo, undoStep{kind: kind, before: before.Clone()})
	if len(s.undo) > undoCapacity {
		s.undo = s.undo[1:]
	}
}

// Undo reverts the last toggle, delete, priority change or move.
func (s *Service) Undo() (string, error) {
	s.mu.Lock()
	if len(s.undo) == 0 {
		s.mu.Unlock()
		return "Nothing to undo", nil
	}
	step := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.mu.Unlock()
	c, cancel := ctx()
	defer cancel()
	if err := s.db.RestoreTask(c, step.before); err != nil {
		return "", err
	}
	return "✓ Undid " + step.kind, nil
}

// CanUndo reports whether Undo has anything to revert.
func (s *Service) CanUndo() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.undo) > 0
}

func (s *Service) ToggleDone(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	target, verb := model.StatusDone, "Marked done"
	if task.Status == model.StatusDone {
		target, verb = model.StatusTodo, "Marked todo"
	}
	if err := s.db.SetStatus(c, id, target); err != nil {
		return "", err
	}
	s.pushUndo("toggle", task)
	return "✓ " + verb + " " + quote(task.Title), nil
}

func parseStatus(raw string) (model.Status, bool) {
	switch model.Status(raw) {
	case model.StatusTodo, model.StatusInProgress, model.StatusDone:
		return model.Status(raw), true
	default:
		return "", false
	}
}

func statusDisplay(s model.Status) string {
	switch s {
	case model.StatusInProgress:
		return "In progress"
	case model.StatusDone:
		return "Done"
	default:
		return "To do"
	}
}

// SetStatus moves a task to todo, in_progress, or done. Leaving in_progress
// stops any running timer or active agent on the task; entering in_progress
// starts any agent queued on it.
func (s *Service) SetStatus(id int64, status string) (string, error) {
	target, ok := parseStatus(status)
	if !ok {
		return "", fmt.Errorf("unknown status %q", status)
	}
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	if task.Status == target {
		return "Already in " + statusDisplay(target), nil
	}
	var stoppedAgent string
	if target == model.StatusTodo || target == model.StatusDone {
		if task.Running() != nil || (task.AgentRun != nil && task.AgentRun.Status.Active()) {
			name, err := agent.StopTask(c, s.db, id, stopAgentRun)
			if err != nil {
				return "", err
			}
			stoppedAgent = name
		}
	}
	if err := s.db.SetStatus(c, id, target); err != nil {
		return "", err
	}
	s.pushUndo("status", task)
	msg := "✓ Moved " + quote(task.Title) + " to " + statusDisplay(target)
	if target == model.StatusDone {
		msg = "✓ Marked " + quote(task.Title) + " done"
	}
	if stoppedAgent != "" {
		msg += " · ■ stopped " + stoppedAgent
	}
	if target == model.StatusInProgress && task.PendingAgent != "" {
		name, err := agent.StartPending(c, s.db, s.dbPath, id, startAgentRun)
		if err != nil {
			return "", fmt.Errorf("Moved to In progress, but %s didn't start: %w", name, err)
		}
		if name != "" {
			msg += " · ▶ " + name + " is working on it (" + sessionLabel(s.projectSession(c, task.ProjectID)) + ")"
		}
	}
	return msg, nil
}

func (s *Service) DeleteTask(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	if task.AgentRun != nil && task.AgentRun.Status.Active() {
		return "", fmt.Errorf("Stop %s before deleting the task", agent.Name(task.AgentRun.Agent))
	}
	if err := s.db.DeleteTask(c, id); err != nil {
		return "", err
	}
	s.pushUndo("delete", task)
	return "✓ Deleted " + quote(task.Title), nil
}

var priorityNames = []string{"no priority", "low priority", "medium priority", "high priority"}

func (s *Service) SetPriority(id int64, priority int) (string, error) {
	if priority < 0 || priority >= len(priorityNames) {
		return "", errors.New("unknown priority")
	}
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	if err := s.db.SetPriority(c, id, model.Priority(priority)); err != nil {
		return "", err
	}
	s.pushUndo("priority", task)
	return "✓ " + strings.ToUpper(priorityNames[priority][:1]) + priorityNames[priority][1:], nil
}

func (s *Service) MoveTask(id, projectID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	project, err := s.db.ProjectByID(c, projectID)
	if err != nil {
		return "", err
	}
	if task.ProjectID == projectID {
		return "Already in " + project.Name, nil
	}
	if err := s.db.MoveTask(c, id, projectID); err != nil {
		return "", err
	}
	s.pushUndo("move", task)
	return "✓ Moved to " + project.Name, nil
}

// SetSubtaskDone ticks or unticks a subtask. Ticking the last open one marks
// the task done, and the returned message says so.
func (s *Service) SetSubtaskDone(taskID, subtaskID int64, done bool) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	completed, err := s.db.SetSubtaskDone(c, taskID, subtaskID, done)
	if err != nil || !completed {
		return "", err
	}
	s.pushUndo("toggle", task)
	return "✓ All subtasks done, marked " + quote(task.Title) + " done", nil
}

// ToggleTimer starts timing a task, or stops its timer if it is running.
// Other tasks' timers keep running, so tasks can be worked on in parallel.
func (s *Service) ToggleTimer(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, id)
	if err != nil {
		return "", err
	}
	if run := task.Running(); run != nil {
		elapsed := run.Duration(time.Now())
		// Stopping the task stops its agent too; starting it again
		// resumes the agent.
		name, err := agent.StopTask(c, s.db, id, stopAgentRun)
		switch {
		case err != nil && name != "":
			return "", fmt.Errorf("Stopped, but %s didn't stop: %w", name, err)
		case err != nil:
			return "", err
		}
		msg := "■ Stopped " + quote(task.Title) + " after " + FormatDuration(elapsed)
		if name != "" {
			msg += " · ■ stopped " + name
		}
		return msg, nil
	}
	if task.Status == model.StatusDone {
		return "", errors.New("Reopen the task to track time on it")
	}
	// Starting the task hands it to the agent queued on it, or resumes the
	// agent that was stopped with it.
	name, resumed, err := agent.StartTask(c, s.db, s.dbPath, id, startAgentRun, resumeAgentRun)
	switch {
	case err != nil && name == "":
		return "", err
	case err != nil:
		return "", fmt.Errorf("Started, but %s didn't start: %w", name, err)
	}
	msg := "▶ Timing " + quote(task.Title)
	switch {
	case resumed:
		msg += " · ▶ " + name + " is resuming where it left off"
	case name != "":
		msg += " · ▶ " + name + " is working on it (" + sessionLabel(s.projectSession(c, task.ProjectID)) + ")"
	}
	return msg, nil
}

// StopTimer stops every running timer, and the agents working on those
// tasks.
func (s *Service) StopTimer() (string, error) {
	c, cancel := ctx()
	defer cancel()
	n, names, err := agent.StopAllTasks(c, s.db, stopAgentRun)
	if err != nil {
		return "", err
	}
	msg := "■ Timer stopped"
	if n > 1 {
		msg = fmt.Sprintf("■ Stopped %d timers", n)
	}
	if len(names) > 0 {
		msg += " · ■ stopped " + strings.Join(names, ", ")
	}
	return msg, nil
}

// FormatDuration renders a duration the way the TUI does: 45s, 12m, 1h 05m.
func FormatDuration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	}
}

type ReportRow struct {
	TaskID   int64  `json:"taskId"`
	Title    string `json:"title"`
	Project  string `json:"project"`
	Status   string `json:"status"`
	Sessions int    `json:"sessions"`
	// LoggedSeconds is finished time in the period; RunningSince is set
	// while the task's timer runs, clipped to the start of the period.
	LoggedSeconds float64    `json:"loggedSeconds"`
	RunningSince  *time.Time `json:"runningSince"`
}

// TimeReport lists time logged per task in a period: today, week (from
// Monday) or all.
func (s *Service) TimeReport(period string) ([]ReportRow, error) {
	c, cancel := ctx()
	defer cancel()
	now := time.Now()
	var since time.Time
	switch period {
	case "today":
		y, m, d := now.Date()
		since = time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	case "week":
		y, m, d := now.Date()
		offset := (int(now.Weekday()) + 6) % 7
		since = time.Date(y, m, d-offset, 0, 0, 0, 0, now.Location())
	case "all", "":
	default:
		return nil, fmt.Errorf("unknown period %q", period)
	}
	rows, err := s.db.TimeReport(c, since)
	if err != nil {
		return nil, err
	}
	out := make([]ReportRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, ReportRow{
			TaskID: r.TaskID, Title: r.Title, Project: r.Project, Status: string(r.Status),
			Sessions: r.Sessions, LoggedSeconds: r.Logged.Seconds(), RunningSince: r.RunningSince,
		})
	}
	return out, nil
}

func (s *Service) CreateProject(name string) (model.Project, error) {
	c, cancel := ctx()
	defer cancel()
	return s.db.CreateProject(c, name)
}

func sessionLabel(session model.AgentSession) string {
	if model.ParseAgentSession(string(session)) == model.SessionSame {
		return "same session"
	}
	return "separate session"
}

func (s *Service) projectSession(c context.Context, projectID int64) model.AgentSession {
	if p, err := s.db.ProjectByID(c, projectID); err == nil {
		return model.ParseAgentSession(string(p.AgentSession))
	}
	return model.SessionSeparate
}

// CreateProjectWithSettings makes a project and stores its agent settings
// in one step, as the new project dialog asks for both. If the settings
// can't be saved the project isn't kept.
func (s *Service) CreateProjectWithSettings(name, sourcePath, rules, access, session string) (model.Project, error) {
	c, cancel := ctx()
	defer cancel()
	if _, err := store.CleanSourcePath(sourcePath); err != nil {
		return model.Project{}, err
	}
	project, err := s.db.CreateProject(c, name)
	if err != nil {
		return model.Project{}, err
	}
	if _, err := s.db.UpdateProjectSettings(c, project.ID, sourcePath, rules, model.ParseAgentAccess(access), model.ParseAgentSession(session)); err != nil {
		_, _ = s.db.DeleteProject(c, project.ID)
		return model.Project{}, err
	}
	return s.db.ProjectByID(c, project.ID)
}

func (s *Service) RenameProject(id int64, name string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.db.RenameProject(c, id, name); err != nil {
		return "", err
	}
	return "✓ Renamed to " + strings.TrimSpace(name), nil
}

func (s *Service) DeleteProject(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	project, err := s.db.ProjectByID(c, id)
	if err != nil {
		return "", err
	}
	deleted, err := s.db.DeleteProject(c, id)
	if err != nil {
		return "", err
	}
	msg := "✓ Deleted " + project.Name
	if deleted > 0 {
		msg += fmt.Sprintf(" and %d %s", deleted, plural(deleted, "task", "tasks"))
	}
	return msg, nil
}

// SaveProjectSettings stores the folder agents work in, the rules they
// follow, their access level ("full" or "guarded"), and their session mode
// ("separate" or "same").
func (s *Service) SaveProjectSettings(id int64, sourcePath, rules, access, session string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	if _, err := s.db.UpdateProjectSettings(c, id, sourcePath, rules, model.ParseAgentAccess(access), model.ParseAgentSession(session)); err != nil {
		return "", err
	}
	return "✓ Saved agent settings", nil
}

func (s *Service) RenameTag(id int64, name string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.db.RenameTag(c, id, name); err != nil {
		return "", err
	}
	return "✓ Renamed tag", nil
}

func (s *Service) DeleteTag(id int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	n, err := s.db.DeleteTag(c, id)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("✓ Deleted tag from %d %s", n, plural(n, "task", "tasks")), nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// StartAgent assigns an agent to a task. It works in the project's source
// folder and leaves the task ready for review. An agent only works on a
// started task: on any other it waits until the task is started.
func (s *Service) StartAgent(taskID int64, kindID string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	kind, ok := agent.Lookup(kindID)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", kindID)
	}
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	if task.Status == model.StatusDone {
		return "", errors.New("Task is done; reopen it to assign an agent")
	}
	started, err := agent.Assign(c, s.db, s.dbPath, taskID, kind.ID, startAgentRun)
	if err != nil {
		return "", err
	}
	sess := sessionLabel(s.projectSession(c, task.ProjectID))
	if !started {
		return "◇ " + kind.Name + " will start on " + quote(task.Title) + " when you start it (" + sess + ")", nil
	}
	return "▶ " + kind.Name + " is working on " + quote(task.Title) + " (" + sess + ")", nil
}

// UnassignAgent drops the agent queued on a task before it starts.
func (s *Service) UnassignAgent(taskID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	if task.PendingAgent == "" {
		return "No agent is queued on this task", nil
	}
	if err := s.db.SetPendingAgent(c, taskID, ""); err != nil {
		return "", err
	}
	return "✓ Unassigned " + agent.Name(task.PendingAgent), nil
}

func (s *Service) StopAgent(taskID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	run := task.AgentRun
	if run == nil || !run.Status.Active() {
		return "", errors.New("No agent is working on this task")
	}
	if err := stopAgentRun(c, s.db, *run); err != nil {
		return "", err
	}
	return "■ Stopped " + agent.Name(run.Agent), nil
}

// AnswerQuestion sends the user's answer to a question an agent is
// waiting on: one of its choices (Allow or Deny for an approval) or their
// own words.
func (s *Service) AnswerQuestion(questionID int64, answer string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	q, err := s.db.Question(c, questionID)
	if err != nil {
		return "", err
	}
	if err := s.db.AnswerQuestion(c, questionID, answer); err != nil {
		return "", err
	}
	name := "the agent"
	if q.Agent != "" {
		name = agent.Name(q.Agent)
	}
	return fmt.Sprintf("▶ Sent “%s” to %s", clipText(strings.TrimSpace(answer), 40), name), nil
}

func clipText(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit-1]) + "…"
	}
	return s
}

// ResumeAgent continues the task's last agent run, which was stopped or
// interrupted, from where it left off instead of starting over.
func (s *Service) ResumeAgent(taskID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	if task.Status == model.StatusDone {
		return "", errors.New("Task is done; reopen it to resume the agent")
	}
	run := task.AgentRun
	if run == nil || !run.CanResume() {
		return "", errors.New("There is no stopped agent run to resume on this task")
	}
	if _, err := resumeAgentRun(c, s.db, s.dbPath, *run); err != nil {
		return "", err
	}
	return "▶ " + agent.Name(run.Agent) + " is resuming " + quote(task.Title) + " where it left off", nil
}

// AgentLog is the end of an agent run's log, with the run's current state.
type AgentLog struct {
	Run     model.AgentRun `json:"run"`
	Name    string         `json:"name"`
	Content string         `json:"content"`
	// Spans is Content split into highlighted runs; "\n" runs separate lines.
	Spans []logsyntax.Span `json:"spans"`
}

func (s *Service) AgentLog(runID int64) (AgentLog, error) {
	c, cancel := ctx()
	defer cancel()
	run, err := s.db.AgentRun(c, runID)
	if err != nil {
		return AgentLog{}, err
	}
	out := AgentLog{Run: run, Name: agent.Name(run.Agent)}
	content, err := agent.ReadLogTail(run.LogPath, logTailBytes)
	switch {
	case os.IsNotExist(err):
		content = "The log is empty so far."
	case err != nil:
		content = "Couldn't read the log: " + err.Error()
	default:
		out.Spans = logsyntax.Flatten(logsyntax.Highlight(strings.TrimRight(content, "\n")))
	}
	out.Content = strings.TrimRight(content, "\n")
	return out, nil
}

// OpenAgentInstall opens an agent's installation webpage in the browser.
func (s *Service) OpenAgentInstall(kindID string) (string, error) {
	kind, ok := agent.Lookup(kindID)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", kindID)
	}
	if kind.InstallURL == "" {
		return "", fmt.Errorf("no installation page for %s", kind.Name)
	}
	if err := openURL(kind.InstallURL); err != nil {
		return "", fmt.Errorf("couldn't open %s installation page: %w", kind.Name, err)
	}
	return "↗ Opened " + kind.Name + " installation page", nil
}

// SaveAgentSettings stores per-agent settings configured on the Agents screen.
func (s *Service) SaveAgentSettings(in AgentSettingsInput) (string, error) {
	kind, ok := agent.Lookup(in.AgentID)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", in.AgentID)
	}
	c, cancel := ctx()
	defer cancel()
	if _, err := s.db.UpdateAgentSettings(c, model.AgentSettings{
		AgentID:      kind.ID,
		Enabled:      in.Enabled,
		BinaryPath:   in.BinaryPath,
		Model:        in.Model,
		Effort:       in.Effort,
		ExtraArgs:    in.ExtraArgs,
		Instructions: in.Instructions,
	}); err != nil {
		return "", err
	}
	return "✓ Saved " + kind.Name + " settings", nil
}

// ResetAgentSettings clears custom settings for an agent, restoring defaults.
func (s *Service) ResetAgentSettings(agentID string) (string, error) {
	kind, ok := agent.Lookup(agentID)
	if !ok {
		return "", fmt.Errorf("unknown agent %q", agentID)
	}
	c, cancel := ctx()
	defer cancel()
	if err := s.db.ResetAgentSettings(c, kind.ID); err != nil {
		return "", err
	}
	return "✓ Reset " + kind.Name + " settings to defaults", nil
}

// OpenExternalURL opens an http or https link (for example from Markdown
// task notes) in the user's default browser.
func (s *Service) OpenExternalURL(rawURL string) error {
	return openURL(rawURL)
}

// Skills lists the agent skills installed for the user and, when projectID
// names a project with a source folder, inside that project.
func (s *Service) Skills(projectID int64) ([]agent.Skill, error) {
	dir := ""
	if projectID != 0 {
		c, cancel := ctx()
		defer cancel()
		project, err := s.db.ProjectByID(c, projectID)
		if err != nil {
			return nil, err
		}
		dir = project.SourcePath
	}
	skills := agent.Skills(dir)
	if skills == nil {
		skills = []agent.Skill{}
	}
	return skills, nil
}

// SetTaskSkills replaces the agent skills picked for a task.
func (s *Service) SetTaskSkills(taskID int64, skills []string) (string, error) {
	c, cancel := ctx()
	defer cancel()
	task, err := s.db.Task(c, taskID)
	if err != nil {
		return "", err
	}
	skills = model.NormalizeSkills(skills)
	if err := s.db.SetTaskSkills(c, taskID, skills); err != nil {
		return "", err
	}
	if len(skills) == 0 {
		return "✓ Cleared skills on " + quote(task.Title), nil
	}
	return fmt.Sprintf("✓ %d %s on %s", len(skills), plural(len(skills), "skill", "skills"), quote(task.Title)), nil
}
