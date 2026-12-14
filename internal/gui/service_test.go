package gui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

func newTestService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tickbox.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.CreateProject(context.Background(), "Inbox"); err != nil {
		t.Fatal(err)
	}
	return NewService(db, path, "test"), db
}

// stubAgents replaces the agent runner so no real agent starts; only
// Claude counts as installed.
func stubAgents(t *testing.T) (started *[]string) {
	t.Helper()
	started = new([]string)
	oldStart, oldStop, oldInstalled, oldReap := startAgentRun, stopAgentRun, agentInstalled, reapAgentRuns
	agentInstalled = func(k agent.Kind) bool { return k.ID == "claude" }
	reapAgentRuns = func(context.Context, *store.Store) (int, error) { return 0, nil }
	logDir := t.TempDir()
	startAgentRun = func(ctx context.Context, db *store.Store, dbPath string, taskID int64, kind string) (model.AgentRun, error) {
		*started = append(*started, kind)
		run, err := db.StartAgentRun(ctx, taskID, kind, func(id int64) string { return filepath.Join(logDir, "run.log") })
		if err != nil {
			return run, err
		}
		return run, db.MarkAgentRunRunning(ctx, run.ID, os.Getpid())
	}
	stopAgentRun = func(ctx context.Context, db *store.Store, run model.AgentRun) error {
		return db.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "Stopped by you.", nil)
	}
	t.Cleanup(func() {
		startAgentRun, stopAgentRun, agentInstalled, reapAgentRuns = oldStart, oldStop, oldInstalled, oldReap
	})
	return started
}

// inbox is the test project made by newTestService.
func inbox(t *testing.T, s *Service) int64 {
	t.Helper()
	snap, err := s.Snapshot(Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Projects) == 0 {
		t.Fatal("no projects")
	}
	return snap.Projects[0].ID
}

func TestSnapshotOpensOnHome(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	ctx := context.Background()
	idle := model.Task{ProjectID: project, Title: "Idle", Status: model.StatusTodo}
	busy := model.Task{ProjectID: project, Title: "Busy", Status: model.StatusInProgress}
	for _, task := range []*model.Task{&idle, &busy} {
		if err := db.CreateTask(ctx, task, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Home (no project, or one that's gone) lists the running tasks.
	snap, err := s.Snapshot(Query{ProjectID: 999})
	if err != nil {
		t.Fatal(err)
	}
	if snap.ProjectID != 0 || len(snap.Tasks) != len(snap.Active) {
		t.Fatalf("home: project = %d, tasks = %d, active = %d", snap.ProjectID, len(snap.Tasks), len(snap.Active))
	}
	for _, task := range snap.Tasks {
		if task.ID == idle.ID {
			t.Fatal("Home lists a task that isn't running")
		}
	}
	// Home has its charts: two weeks, ending today with the two new tasks.
	if days := snap.Charts.Days; len(days) != store.ChartDays || days[len(days)-1].Created != 2 ||
		days[len(days)-1].Date != time.Now().Format("2006-01-02") || len(snap.Charts.OpenByPriority) != 4 {
		t.Fatalf("home charts = %+v", snap.Charts)
	}
	if snap, _ := s.Snapshot(Query{ProjectID: project}); snap.ProjectID != project || len(snap.Tasks) != 2 {
		t.Fatalf("project: id = %d, tasks = %d; want %d with 2", snap.ProjectID, len(snap.Tasks), project)
	}
	if snap.Tasks == nil {
		t.Fatal("tasks should be an empty list, not null, for the frontend")
	}
	if len(snap.Agents) != len(agent.Kinds) || !snap.Agents[0].Installed {
		t.Fatalf("agents = %+v", snap.Agents)
	}
}

func TestSaveTaskRoundTripsSubtasksAndTags(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	res, err := s.SaveTask(TaskInput{
		ProjectID: project, Title: "  Ship the GUI ", Priority: 2, Due: "2030-01-02 09:30",
		Tags: "#gui #release", Notes: "Some notes\n- [ ] build\n- [x] design",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Message, "Ship the GUI") || res.AgentError != "" {
		t.Fatalf("result = %+v", res)
	}
	task, err := db.Task(context.Background(), res.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if task.Title != "Ship the GUI" || task.Notes != "Some notes" || len(task.Subtasks) != 2 || !task.Subtasks[1].Done ||
		len(task.Tags) != 2 || task.Priority != model.PriorityMedium || task.DueAt == nil {
		t.Fatalf("task = %+v", task)
	}

	// Editing loads subtasks back into the notes, and saving keeps them.
	in, err := s.EditInput(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if in.Notes != "Some notes\n- [ ] build\n- [x] design" || in.Tags != "#gui #release" || in.Due == "" {
		t.Fatalf("edit input = %+v", in)
	}
	in.Title = "Ship the GUI today"
	if _, err := s.SaveTask(in); err != nil {
		t.Fatal(err)
	}
	task, _ = db.Task(context.Background(), task.ID)
	if task.Title != "Ship the GUI today" || len(task.Subtasks) != 2 || task.DueAt == nil {
		t.Fatalf("after edit = %+v", task)
	}
}

func TestSaveTaskRejectsBadInput(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	if _, err := s.SaveTask(TaskInput{ProjectID: project, Title: "  "}); err == nil {
		t.Fatal("saved a task without a title")
	}
	if _, err := s.SaveTask(TaskInput{ProjectID: project, Title: "x", Due: "someday maybe"}); err == nil || !strings.Contains(err.Error(), "Due") {
		t.Fatalf("bad due date: err = %v", err)
	}
	if d := s.ParseDue("someday maybe"); d.Error == "" {
		t.Fatal("ParseDue accepted nonsense")
	}
	if d := s.ParseDue("2030-01-02 09:30"); d.At == nil || d.Text == "" {
		t.Fatalf("ParseDue = %+v", d)
	}
}

func TestSaveTaskStartsAgent(t *testing.T) {
	s, db := newTestService(t)
	started := stubAgents(t)
	project := inbox(t, s)

	// Without a source folder nothing is saved.
	_, err := s.SaveTask(TaskInput{ProjectID: project, Title: "Agent task", Agent: "claude"})
	if err == nil || !strings.Contains(err.Error(), "source location") {
		t.Fatalf("err = %v", err)
	}
	if snap, _ := s.Snapshot(Query{}); len(snap.Tasks) != 0 {
		t.Fatal("task saved even though its agent couldn't work")
	}

	if snap, _ := s.Snapshot(Query{ProjectID: project}); snap.Projects[len(snap.Projects)-1].AgentAccess != model.AccessFull {
		t.Fatal("projects don't default to full access")
	}
	if snap, _ := s.Snapshot(Query{ProjectID: project}); snap.Projects[len(snap.Projects)-1].AgentSession != model.SessionSeparate {
		t.Fatal("projects don't default to separate session")
	}
	if _, err := s.SaveProjectSettings(project, t.TempDir(), "Be careful.", "guarded", "same"); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.db.ProjectByID(context.Background(), project); p.AgentAccess != model.AccessGuarded || p.AgentSession != model.SessionSame {
		t.Fatalf("access=%q session=%q, want guarded, same", p.AgentAccess, p.AgentSession)
	}
	res, err := s.SaveTask(TaskInput{ProjectID: project, Title: "Agent task", Agent: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	// The new task isn't started, so its agent waits for it.
	if len(*started) != 0 || !strings.Contains(res.Message, "starts when you start the task") {
		t.Fatalf("started = %v, result = %+v", *started, res)
	}
	in, _ := s.EditInput(res.TaskID)
	if in.Agent != "claude" {
		t.Fatalf("edit input agent = %q, want the queued one", in.Agent)
	}
	// Saving the edit unchanged keeps it queued without starting it.
	if _, err := s.SaveTask(in); err != nil || len(*started) != 0 {
		t.Fatalf("err = %v, started = %v", err, *started)
	}
	msg, err := s.ToggleTimer(res.TaskID)
	if err != nil || !strings.Contains(msg, "Claude Code is working on it") || !strings.Contains(msg, "same session") || len(*started) != 1 {
		t.Fatalf("ToggleTimer = %q, %v; started = %v", msg, err, *started)
	}
	if task, _ := db.Task(context.Background(), res.TaskID); task.PendingAgent != "" {
		t.Fatalf("pending agent left after starting: %q", task.PendingAgent)
	}

	// Editing while it works can't start another.
	in, _ = s.EditInput(res.TaskID)
	in.Agent = "claude"
	if _, err := s.SaveTask(in); err == nil || !strings.Contains(err.Error(), "already working") {
		t.Fatalf("err = %v", err)
	}

	// A second task in the same project gets its own agent, working in
	// parallel with the first.
	res2, err := s.SaveTask(TaskInput{ProjectID: project, Title: "Second", Agent: "claude"})
	if err != nil || res2.AgentError != "" {
		t.Fatalf("res = %+v, err = %v", res2, err)
	}
	if msg, err := s.ToggleTimer(res2.TaskID); err != nil || !strings.Contains(msg, "working on it") {
		t.Fatalf("ToggleTimer(second) = %q, %v", msg, err)
	}
	if task, _ := db.Task(context.Background(), res2.TaskID); task.PendingAgent != "" || len(*started) != 2 || task.AgentRun == nil || !task.AgentRun.Status.Active() {
		t.Fatalf("pending = %q, started = %v, run = %+v", task.PendingAgent, *started, task.AgentRun)
	}
	if first, _ := db.Task(context.Background(), res.TaskID); first.AgentRun == nil || !first.AgentRun.Status.Active() {
		t.Fatalf("the first agent stopped when the second started: %+v", first.AgentRun)
	}
	if msg, err := s.StopAgent(res2.TaskID); err != nil || !strings.Contains(msg, "Stopped") {
		t.Fatalf("StopAgent(second) = %q, %v", msg, err)
	}
	// StartAgent on an unstarted task queues too.
	res3, err := s.SaveTask(TaskInput{ProjectID: project, Title: "Third"})
	if err != nil {
		t.Fatal(err)
	}
	if msg, err := s.StartAgent(res3.TaskID, "claude"); err != nil || !strings.Contains(msg, "when you start it") {
		t.Fatalf("StartAgent = %q, %v", msg, err)
	}
	if msg, err := s.UnassignAgent(res3.TaskID); err != nil || !strings.Contains(msg, "Unassigned") {
		t.Fatalf("UnassignAgent = %q, %v", msg, err)
	}

	if msg, err := s.StopAgent(res.TaskID); err != nil || !strings.Contains(msg, "Stopped") {
		t.Fatalf("StopAgent = %q, %v", msg, err)
	}
	task, _ := db.Task(context.Background(), res.TaskID)
	if task.AgentRun == nil || task.AgentRun.Status != model.AgentCancelled {
		t.Fatalf("run = %+v", task.AgentRun)
	}
	log, err := s.AgentLog(task.AgentRun.ID)
	if err != nil || log.Name != "Claude Code" || log.Content == "" {
		t.Fatalf("log = %+v, %v", log, err)
	}
}

func TestToggleDeletePriorityMoveAndUndo(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	ctx := context.Background()
	project := inbox(t, s)
	other, err := s.CreateProject("Work")
	if err != nil {
		t.Fatal(err)
	}
	res, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "Thing"})
	id := res.TaskID

	if msg, _ := s.Undo(); msg != "Nothing to undo" || s.CanUndo() {
		t.Fatalf("undo on empty stack = %q", msg)
	}
	if _, err := s.ToggleDone(id); err != nil {
		t.Fatal(err)
	}
	if task, _ := db.Task(ctx, id); task.Status != model.StatusDone {
		t.Fatalf("status = %s", task.Status)
	}
	if _, err := s.SetPriority(id, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveTask(id, other.ID); err != nil {
		t.Fatal(err)
	}
	if task, _ := db.Task(ctx, id); task.ProjectID != other.ID || task.Priority != model.PriorityHigh {
		t.Fatalf("task = %+v", task)
	}
	for _, want := range []string{"move", "priority", "toggle"} {
		msg, err := s.Undo()
		if err != nil || !strings.Contains(msg, want) {
			t.Fatalf("undo = %q, %v; want %s", msg, err, want)
		}
	}
	task, _ := db.Task(ctx, id)
	if task.Status != model.StatusTodo || task.Priority != model.PriorityNone || task.ProjectID != project {
		t.Fatalf("after undo = %+v", task)
	}

	if _, err := s.DeleteTask(id); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Task(ctx, id); err == nil {
		t.Fatal("task still there after delete")
	}
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Task(ctx, id); err != nil {
		t.Fatalf("undo didn't restore the deleted task: %v", err)
	}
}

func TestTimerAndReport(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	res, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "Timed"})
	if msg, err := s.ToggleTimer(res.TaskID); err != nil || !strings.HasPrefix(msg, "▶") {
		t.Fatalf("start = %q, %v", msg, err)
	}
	snap, _ := s.Snapshot(Query{})
	if len(snap.Running) != 1 || snap.Running[0].TaskID != res.TaskID {
		t.Fatalf("running = %+v", snap.Running)
	}
	rows, err := s.TimeReport("today")
	if err != nil || len(rows) != 1 || rows[0].RunningSince == nil {
		t.Fatalf("report = %+v, %v", rows, err)
	}
	if msg, err := s.ToggleTimer(res.TaskID); err != nil || !strings.HasPrefix(msg, "■") {
		t.Fatalf("stop = %q, %v", msg, err)
	}
	if _, err := s.TimeReport("fortnight"); err == nil {
		t.Fatal("accepted an unknown period")
	}
	if _, err := s.ToggleDone(res.TaskID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ToggleTimer(res.TaskID); err == nil {
		t.Fatal("timed a done task")
	}
}

func TestProjectsAndTags(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	if _, err := s.RenameProject(project, "Elsewhere"); err != nil {
		t.Fatalf("rename Inbox: %v", err)
	}
	p, err := s.CreateProject("Side")
	if err != nil {
		t.Fatal(err)
	}
	res, _ := s.SaveTask(TaskInput{ProjectID: p.ID, Title: "Tagged", Tags: "#one"})
	if _, err := s.RenameProject(p.ID, "Side quest"); err != nil {
		t.Fatal(err)
	}
	snap, _ := s.Snapshot(Query{Tag: "one"})
	if snap.ProjectID != 0 || len(snap.Tasks) != 1 || snap.Tasks[0].ID != res.TaskID {
		t.Fatalf("tag filter: project=%d tasks=%+v", snap.ProjectID, snap.Tasks)
	}
	tag := snap.Tags[0]
	if _, err := s.RenameTag(tag.ID, "two"); err != nil {
		t.Fatal(err)
	}
	if msg, err := s.DeleteTag(tag.ID); err != nil || !strings.Contains(msg, "1 task") {
		t.Fatalf("delete tag = %q, %v", msg, err)
	}
	msg, err := s.DeleteProject(p.ID)
	if err != nil || !strings.Contains(msg, "and 1 task") {
		t.Fatalf("delete project = %q, %v", msg, err)
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		45 * time.Second:              "45s",
		12 * time.Minute:              "12m",
		time.Hour + 5*time.Minute:     "1h 05m",
		26*time.Hour + 59*time.Minute: "26h 59m",
	} {
		if got := FormatDuration(d); got != want {
			t.Errorf("FormatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestParallelTimers(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	a, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "A"})
	b, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "B"})
	for _, id := range []int64{a.TaskID, b.TaskID} {
		if _, err := s.ToggleTimer(id); err != nil {
			t.Fatal(err)
		}
	}
	snap, _ := s.Snapshot(Query{})
	if len(snap.Running) != 2 || snap.Running[0].TaskID != a.TaskID || snap.Running[1].TaskID != b.TaskID {
		t.Fatalf("running = %+v, want A and B", snap.Running)
	}
	if msg, err := s.StopTimer(); err != nil || msg != "■ Stopped 2 timers" {
		t.Fatalf("StopTimer = %q, %v", msg, err)
	}
	if snap, _ := s.Snapshot(Query{}); len(snap.Running) != 0 {
		t.Fatalf("running after stop = %+v", snap.Running)
	}
}

func TestDoneEventWhenTaskIsDone(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	res, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "Ring"})

	rang := 0
	var notes []string
	s.notifyDone = func() { rang++ }
	s.osNotify = func(title, body string) bool { notes = append(notes, title+": "+body); return true }
	ctx := context.Background()
	s.checkDone(ctx)
	s.checkDone(ctx)
	if rang != 0 {
		t.Fatalf("rang %d times before anything was done", rang)
	}
	if _, err := s.ToggleDone(res.TaskID); err != nil {
		t.Fatal(err)
	}
	s.checkDone(ctx)
	s.checkDone(ctx)
	if rang != 1 {
		t.Fatalf("rang %d times after the task was done, want 1", rang)
	}
	if len(notes) != 1 || notes[0] != "Task done: Ring" {
		t.Fatalf("notifications = %q", notes)
	}

	// Turned off from the frontend: the sound still plays, no notification.
	s.SetNotifications(false)
	other, _ := s.SaveTask(TaskInput{ProjectID: project, Title: "Quiet"})
	if _, err := s.ToggleDone(other.TaskID); err != nil {
		t.Fatal(err)
	}
	s.checkDone(ctx)
	if rang != 2 || len(notes) != 1 {
		t.Fatalf("with notifications off: %d sounds, %d notifications", rang, len(notes))
	}
}

func TestCreateProjectWithSettings(t *testing.T) {
	s, db := newTestService(t)
	dir := t.TempDir()
	project, err := s.CreateProjectWithSettings("Website", dir, "Run the tests", "guarded", "same")
	if err != nil {
		t.Fatal(err)
	}
	if project.Name != "Website" || project.SourcePath != dir || project.AgentRules != "Run the tests" || project.AgentAccess != model.AccessGuarded || project.AgentSession != model.SessionSame {
		t.Fatalf("project = %+v", project)
	}
	// Omitting session defaults to separate session.
	sepProject, err := s.CreateProjectWithSettings("Mobile", dir, "", "full", "")
	if err != nil {
		t.Fatal(err)
	}
	if sepProject.AgentSession != model.SessionSeparate {
		t.Fatalf("default session = %q, want separate", sepProject.AgentSession)
	}
	// A bad folder is refused before anything is made.
	if _, err := s.CreateProjectWithSettings("Other", filepath.Join(dir, "missing"), "", "full", "separate"); err == nil {
		t.Fatal("missing folder accepted")
	}
	projects, _ := db.Projects(context.Background())
	for _, p := range projects {
		if p.Name == "Other" {
			t.Fatal("project kept after its settings were refused")
		}
	}
}

func TestAgentsSnapshotAndInstallURL(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t)
	oldPath, oldOpen := agentPath, openURL
	agentPath = func(k agent.Kind) string {
		if k.ID == "claude" {
			return "/usr/local/bin/claude"
		}
		return ""
	}
	var opened string
	openURL = func(raw string) error {
		opened = raw
		return nil
	}
	t.Cleanup(func() { agentPath, openURL = oldPath, oldOpen })

	snap, err := s.Snapshot(Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Agents) != len(agent.Kinds) {
		t.Fatalf("agents = %d, want %d", len(snap.Agents), len(agent.Kinds))
	}
	if !snap.Agents[0].Installed || snap.Agents[0].Path != "/usr/local/bin/claude" || snap.Agents[0].Binary != "claude" {
		t.Fatalf("installed agent = %+v", snap.Agents[0])
	}
	if snap.Agents[1].Installed || snap.Agents[1].Path != "" || !strings.HasPrefix(snap.Agents[1].InstallURL, "https://") || snap.Agents[1].Description == "" {
		t.Fatalf("missing agent = %+v", snap.Agents[1])
	}

	msg, err := s.OpenAgentInstall("codex")
	if err != nil {
		t.Fatalf("OpenAgentInstall(codex) error = %v", err)
	}
	if !strings.Contains(msg, "Codex") || opened != snap.Agents[1].InstallURL {
		t.Fatalf("OpenAgentInstall(codex) = %q, opened %q", msg, opened)
	}
	if _, err := s.OpenAgentInstall("unknown"); err == nil {
		t.Fatal("OpenAgentInstall accepted unknown agent")
	}
}

func TestTaskLoadsFullDetails(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	project := inbox(t, s)
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := db.UpdateProjectSettings(ctx, project, dir, "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	task := model.Task{
		ProjectID: project,
		Title:     "Investigate latency",
		Notes:     "Check database queries",
		Priority:  model.PriorityHigh,
		Status:    model.StatusInProgress,
		Subtasks:  []model.Subtask{{Title: "Profile"}, {Title: "Fix", Done: true}},
	}
	if err := db.CreateTask(ctx, &task, []string{"perf"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartAgent(task.ID, "claude"); err != nil {
		t.Fatal(err)
	}
	// Mark done so it leaves Home's running list; Task() still returns it.
	if _, err := s.StopAgent(task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ToggleDone(task.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(task.ID)
	if err != nil {
		t.Fatalf("Task(%d) error = %v", task.ID, err)
	}
	if got.Title != task.Title || got.Notes != task.Notes || len(got.Subtasks) != 2 || len(got.Tags) != 1 || got.AgentRun == nil {
		t.Fatalf("Task(%d) = %+v", task.ID, got)
	}
	if _, err := s.Task(999999); err == nil {
		t.Fatal("Task(missing) succeeded")
	}
}

func TestKanbanSnapshotAllProjectsAndSetStatus(t *testing.T) {
	s, db := newTestService(t)
	stubAgents(t)
	ctx := context.Background()

	p1 := inbox(t, s)
	p2, err := db.CreateProject(ctx, "Backend")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := db.UpdateProjectSettings(ctx, p1, dir, "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}

	// Create tasks across two projects with explicit initial statuses.
	r1, err := s.SaveTask(TaskInput{ProjectID: p1, Title: "Design board", Tags: "#ui", Status: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := s.SaveTask(TaskInput{ProjectID: p2.ID, Title: "Build API", Tags: "#api", Status: "in_progress"})
	if err != nil {
		t.Fatal(err)
	}
	r3, err := s.SaveTask(TaskInput{ProjectID: p2.ID, Title: "Ship docs", Status: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveTask(TaskInput{ProjectID: p1, Title: "Bad", Status: "bogus"}); err == nil {
		t.Fatal("SaveTask accepted unknown status")
	}
	if _, err := s.SaveTask(TaskInput{ProjectID: p1, Title: "Done with agent", Status: "done", Agent: "claude"}); err == nil {
		t.Fatal("SaveTask accepted agent on done task")
	}

	// Snapshot with AllProjects lists every task across all projects (unlike Home).
	snap, err := s.Snapshot(Query{AllProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Tasks) != 3 {
		t.Fatalf("AllProjects snapshot returned %d tasks, want 3", len(snap.Tasks))
	}
	if snap.ProjectID != 0 {
		t.Fatalf("snap.ProjectID = %d, want 0", snap.ProjectID)
	}

	// Filtering to one project and a tag together works on the board.
	filtered, err := s.Snapshot(Query{AllProjects: true, ProjectID: p2.ID, Tag: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Tasks) != 1 || filtered.Tasks[0].ID != r2.TaskID || filtered.ProjectID != p2.ID {
		t.Fatalf("filtered snapshot = %+v", filtered.Tasks)
	}

	// Queue an agent on r1, then move it to In progress: the queued agent starts.
	if _, err := s.StartAgent(r1.TaskID, "claude"); err != nil {
		t.Fatal(err)
	}
	msg, err := s.SetStatus(r1.TaskID, "in_progress")
	if err != nil {
		t.Fatalf("SetStatus(in_progress) error = %v", err)
	}
	if !strings.Contains(msg, "In progress") || !strings.Contains(msg, "Claude Code") {
		t.Fatalf("SetStatus(in_progress) = %q", msg)
	}
	t1, _ := db.Task(ctx, r1.TaskID)
	if t1.Status != model.StatusInProgress || t1.AgentRun == nil || !t1.AgentRun.Status.Active() {
		t.Fatalf("after move to in_progress: status=%s run=%+v", t1.Status, t1.AgentRun)
	}

	// Moving back to To do stops the active agent and timer cleanly.
	msg, err = s.SetStatus(r1.TaskID, "todo")
	if err != nil {
		t.Fatalf("SetStatus(todo) error = %v", err)
	}
	if !strings.Contains(msg, "To do") || !strings.Contains(msg, "stopped Claude Code") {
		t.Fatalf("SetStatus(todo) = %q", msg)
	}
	t1, _ = db.Task(ctx, r1.TaskID)
	if t1.Status != model.StatusTodo || t1.Running() != nil || t1.AgentRun.Status.Active() {
		t.Fatalf("after move to todo: status=%s running=%v run=%+v", t1.Status, t1.Running(), t1.AgentRun)
	}

	// Undo restores the previous status.
	if _, err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	t1, _ = db.Task(ctx, r1.TaskID)
	if t1.Status != model.StatusInProgress {
		t.Fatalf("after undo status = %s, want in_progress", t1.Status)
	}

	// Moving to Done marks completed and sets CompletedAt; no-op when already done.
	if _, err := s.SetStatus(r1.TaskID, "done"); err != nil {
		t.Fatal(err)
	}
	t1, _ = db.Task(ctx, r1.TaskID)
	if t1.Status != model.StatusDone || t1.CompletedAt == nil {
		t.Fatalf("after move to done: status=%s completed=%v", t1.Status, t1.CompletedAt)
	}
	if msg, err := s.SetStatus(r3.TaskID, "done"); err != nil || !strings.Contains(msg, "Already in Done") {
		t.Fatalf("no-op SetStatus = %q, %v", msg, err)
	}
	if _, err := s.SetStatus(r1.TaskID, "invalid"); err == nil {
		t.Fatal("SetStatus accepted invalid status")
	}
}

func TestAgentSettingsService(t *testing.T) {
	s, _ := newTestService(t)
	stubAgents(t) // claude is installed; codex is not installed on PATH
	snap, err := s.Snapshot(Query{})
	if err != nil {
		t.Fatal(err)
	}
	var codex AgentKind
	for _, a := range snap.Agents {
		if a.ID == "codex" {
			codex = a
		}
	}
	if codex.Installed || !codex.Settings.Enabled {
		t.Fatalf("initial codex = %+v, want not installed & enabled", codex)
	}

	// Configuring a custom binary path marks codex installed in Snapshot.
	bin := filepath.Join(t.TempDir(), "codex-custom")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	msg, err := s.SaveAgentSettings(AgentSettingsInput{
		AgentID:      "codex",
		Enabled:      true,
		BinaryPath:   bin,
		Model:        "gpt-5.4",
		Effort:       "high",
		ExtraArgs:    "--profile dev",
		Instructions: "Keep diffs minimal.",
	})
	if err != nil || !strings.Contains(msg, "Saved Codex settings") {
		t.Fatalf("SaveAgentSettings() = %q, %v", msg, err)
	}
	snap, err = s.Snapshot(Query{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range snap.Agents {
		if a.ID == "codex" {
			codex = a
		}
	}
	if !codex.Installed || codex.Path != bin || codex.Settings.Model != "gpt-5.4" || codex.Settings.Effort != "high" {
		t.Fatalf("updated codex = %+v", codex)
	}

	// Invalid agent or invalid effort returns an error.
	if _, err := s.SaveAgentSettings(AgentSettingsInput{AgentID: "unknown", Enabled: true}); err == nil {
		t.Fatal("SaveAgentSettings accepted unknown agent")
	}
	if _, err := s.SaveAgentSettings(AgentSettingsInput{AgentID: "codex", Enabled: true, Effort: "bogus"}); err == nil {
		t.Fatal("SaveAgentSettings accepted invalid effort")
	}

	// Reset restores defaults.
	msg, err = s.ResetAgentSettings("codex")
	if err != nil || !strings.Contains(msg, "Reset Codex settings") {
		t.Fatalf("ResetAgentSettings() = %q, %v", msg, err)
	}
	snap, err = s.Snapshot(Query{})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range snap.Agents {
		if a.ID == "codex" {
			codex = a
		}
	}
	if codex.Installed || !codex.Settings.IsDefault() {
		t.Fatalf("after reset codex = %+v", codex)
	}

	// OpenExternalURL delegates to openURL hook.
	oldOpen := openURL
	var opened string
	openURL = func(raw string) error {
		opened = raw
		return nil
	}
	t.Cleanup(func() { openURL = oldOpen })
	if err := s.OpenExternalURL("https://example.com"); err != nil || opened != "https://example.com" {
		t.Fatalf("OpenExternalURL = %v, opened=%q", err, opened)
	}
}
