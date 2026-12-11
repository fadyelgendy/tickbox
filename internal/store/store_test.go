package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "tickbox.db"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestMigrationsAndProjectSeed(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	projects, err := s.Projects(ctx)
	if err != nil {
		t.Fatalf("Projects() error = %v", err)
	}
	// Inbox is no longer built in: a new database has no projects.
	if len(projects) != 0 {
		t.Fatalf("projects = %+v, want none", projects)
	}
	// A task saved without a project goes to a new General project.
	task := model.Task{Title: "Loose", Status: model.StatusTodo}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	if got, _ := s.Task(ctx, task.ID); got.ProjectName != DefaultProjectName {
		t.Fatalf("task without a project went to %q, want %s", got.ProjectName, DefaultProjectName)
	}
	// Applying again should be harmless.
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
}

func TestTaskCRUDAndRelations(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	due := time.Date(2026, time.December, 5, 17, 0, 0, 0, time.UTC)
	task := model.Task{ProjectName: "Work", Title: "Release", Notes: "important", Priority: model.PriorityHigh, Status: model.StatusInProgress, DueAt: &due}
	if err := s.CreateTask(ctx, &task, []string{"#release", "terminal"}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	if task.ID == 0 || len(task.Tags) != 2 || len(task.Subtasks) != 0 {
		t.Fatalf("created task = %+v", task)
	}
	task.Title = "Release v1"
	task.Subtasks = []model.Subtask{{Title: "tag"}, {Title: "publish", Done: true}}
	if err := s.UpdateTask(ctx, &task, []string{"release", "extra"}); err != nil {
		t.Fatalf("UpdateTask() error = %v", err)
	}
	got, err := s.Task(ctx, task.ID)
	if err != nil {
		t.Fatalf("Task() error = %v", err)
	}
	if got.Title != "Release v1" || len(got.Tags) != 2 || len(got.Subtasks) != 2 || got.Subtasks[1].Done != true {
		t.Fatalf("updated task = %+v", got)
	}

	tasks, err := s.Tasks(ctx, TaskFilter{ProjectName: "Work", Query: "v1 extra", Sort: SortPriority})
	if err != nil {
		t.Fatalf("Tasks() error = %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("filtered tasks = %+v, want one", tasks)
	}

	done := model.StatusDone
	if err := s.SetStatus(ctx, task.ID, done); err != nil {
		t.Fatalf("SetStatus() error = %v", err)
	}
	got, _ = s.Task(ctx, task.ID)
	if got.Status != model.StatusDone || got.CompletedAt == nil {
		t.Fatalf("toggle result = %+v", got)
	}
	doneTasks, _ := s.Tasks(ctx, TaskFilter{View: ViewDone})
	if len(doneTasks) != 1 {
		t.Fatalf("done view = %+v", doneTasks)
	}
}

func TestCascadeDeleteAndRestore(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "Delete me", Status: model.StatusTodo}
	task.Subtasks = []model.Subtask{{Title: "child"}}
	if err := s.CreateTask(ctx, &task, []string{"delete"}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	before, _ := s.Task(ctx, task.ID)
	t.Logf("before task: %+v", before)
	if err := s.DeleteTask(ctx, task.ID); err != nil {
		t.Fatalf("DeleteTask() error = %v", err)
	}
	if _, err := s.Task(ctx, task.ID); err == nil {
		t.Fatal("task survived delete")
	}
	if err := s.RestoreTask(ctx, before); err != nil {
		t.Fatalf("RestoreTask() error = %v", err)
	}
	after, err := s.Task(ctx, task.ID)
	if err != nil {
		t.Fatalf("task was not restored: %v", err)
	}
	if len(after.Subtasks) != 1 || len(after.Tags) != 1 {
		t.Fatalf("restored relations = %+v", after)
	}
}

func TestSeedProducesViews(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	if err := Seed(ctx, s); err != nil {
		t.Fatalf("Seed() error = %v", err)
	}
	stats, err := Counters(ctx, s)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if stats.Total != 14 || stats.Done != 3 || stats.Overdue != 1 || stats.DueToday != 4 || stats.Upcoming != 6 {
		t.Fatalf("seed stats = %+v", stats)
	}
	today, _ := s.Tasks(ctx, TaskFilter{View: ViewToday})
	if len(today) != 5 {
		t.Fatalf("today view has %d tasks, want 5", len(today))
	}
	upcoming, _ := s.Tasks(ctx, TaskFilter{View: ViewUpcoming})
	if len(upcoming) != 6 {
		t.Fatalf("upcoming view has %d tasks, want 6", len(upcoming))
	}
}

func TestProjectCreateRenameDelete(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	project, err := s.CreateProject(ctx, "  Reading   list ")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	if project.Name != "Reading list" {
		t.Fatalf("created name = %q, want collapsed whitespace", project.Name)
	}
	if _, err := s.CreateProject(ctx, "reading LIST"); !errors.Is(err, ErrProjectExists) {
		t.Fatalf("duplicate create error = %v, want ErrProjectExists", err)
	}
	if _, err := s.CreateProject(ctx, "   "); !errors.Is(err, ErrProjectName) {
		t.Fatalf("empty create error = %v, want ErrProjectName", err)
	}

	if err := s.RenameProject(ctx, project.ID, "Books"); err != nil {
		t.Fatalf("RenameProject() error = %v", err)
	}
	other, err := s.CreateProject(ctx, "Other")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	if err := s.RenameProject(ctx, project.ID, "other"); !errors.Is(err, ErrProjectExists) {
		t.Fatalf("rename onto Other error = %v, want ErrProjectExists", err)
	}

	for _, title := range []string{"One", "Two"} {
		task := model.Task{ProjectID: project.ID, Title: title, Status: model.StatusTodo}
		if err := s.CreateTask(ctx, &task, nil); err != nil {
			t.Fatalf("CreateTask() error = %v", err)
		}
	}
	deleted, err := s.DeleteProject(ctx, project.ID)
	if err != nil {
		t.Fatalf("DeleteProject() error = %v", err)
	}
	if deleted != 2 {
		t.Fatalf("deleted = %d, want 2", deleted)
	}
	if st, _ := Counters(ctx, s); st.Total != 0 {
		t.Fatalf("tasks after delete = %d, want 0", st.Total)
	}
	projects, _ := s.Projects(ctx)
	if len(projects) != 1 || projects[0].ID != other.ID {
		t.Fatalf("projects after delete = %+v, want only Other", projects)
	}
}

func TestTagRenameDeleteAndHidingUnused(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "Tagged", Status: model.StatusTodo}
	if err := s.CreateTask(ctx, &task, []string{"#alpha", "#beta"}); err != nil {
		t.Fatalf("CreateTask() error = %v", err)
	}
	tags, err := s.Tags(ctx)
	if err != nil || len(tags) != 2 {
		t.Fatalf("Tags() = %+v, %v; want alpha and beta", tags, err)
	}
	alpha, beta := tags[0], tags[1]

	if err := s.RenameTag(ctx, alpha.ID, "beta"); !errors.Is(err, ErrTagExists) {
		t.Fatalf("rename onto existing tag error = %v, want ErrTagExists", err)
	}
	if err := s.RenameTag(ctx, alpha.ID, "two words"); !errors.Is(err, ErrTagName) {
		t.Fatalf("rename with space error = %v, want ErrTagName", err)
	}
	if err := s.RenameTag(ctx, alpha.ID, "#gamma"); err != nil {
		t.Fatalf("RenameTag() error = %v", err)
	}
	got, _ := s.Task(ctx, task.ID)
	if names := tagNames(got.Tags); len(names) != 2 || names[0] != "gamma" && names[1] != "gamma" {
		t.Fatalf("task tags after rename = %v, want gamma", names)
	}

	detached, err := s.DeleteTag(ctx, beta.ID)
	if err != nil || detached != 1 {
		t.Fatalf("DeleteTag() = %d, %v; want 1 task detached", detached, err)
	}
	got, _ = s.Task(ctx, task.ID)
	if len(got.Tags) != 1 {
		t.Fatalf("task tags after delete = %+v, want only gamma", got.Tags)
	}

	// Removing the last use of a tag hides it from the list.
	got.ProjectName = "Inbox"
	if err := s.UpdateTask(ctx, &got, nil); err != nil {
		t.Fatalf("UpdateTask() error = %v", err)
	}
	if tags, _ := s.Tags(ctx); len(tags) != 0 {
		t.Fatalf("Tags() after removing last use = %+v, want none", tags)
	}
}
