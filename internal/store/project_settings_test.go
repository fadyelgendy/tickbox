package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestUpdateProjectSettings(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	project, err := s.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	dir := t.TempDir()

	source, err := s.UpdateProjectSettings(ctx, project.ID, dir+"/./", "  Run the tests.\nNever push to main.  ", model.AccessFull, model.SessionSeparate)
	if err != nil {
		t.Fatalf("UpdateProjectSettings() error = %v", err)
	}
	if source != dir {
		t.Fatalf("stored source = %q, want cleaned %q", source, dir)
	}
	got, err := s.ProjectByID(ctx, project.ID)
	if err != nil {
		t.Fatalf("ProjectByID() error = %v", err)
	}
	if got.SourcePath != dir || got.AgentRules != "Run the tests.\nNever push to main." {
		t.Fatalf("project = %+v, want source and trimmed rules", got)
	}
	projects, err := s.Projects(ctx)
	if err != nil {
		t.Fatalf("Projects() error = %v", err)
	}
	if projects[0].SourcePath != dir {
		t.Fatalf("Projects()[0].SourcePath = %q, want %q", projects[1].SourcePath, dir)
	}

	// Clearing both fields is allowed.
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "  ", "", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatalf("clearing settings error = %v", err)
	}
	if got, _ := s.ProjectByName(ctx, "Work"); got.SourcePath != "" || got.AgentRules != "" {
		t.Fatalf("project after clearing = %+v", got)
	}

	if _, err := s.UpdateProjectSettings(ctx, 999, dir, "", model.AccessFull, model.SessionSeparate); err == nil {
		t.Fatal("updating a missing project succeeded")
	}
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", strings.Repeat("x", MaxAgentRules+1), model.AccessFull, model.SessionSeparate); err == nil {
		t.Fatal("over-long rules were accepted")
	}
}

func TestCleanSourcePath(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := CleanSourcePath(filepath.Join(dir, "missing")); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Fatalf("missing folder error = %v", err)
	}
	if _, err := CleanSourcePath(file); !errors.Is(err, ErrSourceNotDir) {
		t.Fatalf("file error = %v, want ErrSourceNotDir", err)
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.Mkdir(filepath.Join(home, "code"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := CleanSourcePath("~/code")
	if err != nil || got != filepath.Join(home, "code") {
		t.Fatalf("CleanSourcePath(~/code) = %q, %v", got, err)
	}
}

func TestProjectAgentAccess(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	project, err := s.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	if project.AgentAccess != model.AccessFull {
		t.Fatalf("new project access = %q, want full by default", project.AgentAccess)
	}
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", model.AccessGuarded, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	for _, get := range []func() (model.Project, error){
		func() (model.Project, error) { return s.ProjectByID(ctx, project.ID) },
		func() (model.Project, error) { return s.ProjectByName(ctx, "work") },
		func() (model.Project, error) {
			all, err := s.Projects(ctx)
			if err != nil {
				return model.Project{}, err
			}
			return all[0], nil
		},
	} {
		if got, err := get(); err != nil || got.AgentAccess != model.AccessGuarded {
			t.Fatalf("access = %q (%v), want guarded", got.AgentAccess, err)
		}
	}
	// Anything unknown is stored as full access.
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", "bogus", model.SessionSeparate); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProjectByID(ctx, project.ID); got.AgentAccess != model.AccessFull {
		t.Fatalf("access after bogus = %q, want full", got.AgentAccess)
	}
}

func TestProjectAgentSession(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	project, err := s.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	if project.AgentSession != model.SessionSeparate {
		t.Fatalf("new project session = %q, want separate by default", project.AgentSession)
	}
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}
	for _, get := range []func() (model.Project, error){
		func() (model.Project, error) { return s.ProjectByID(ctx, project.ID) },
		func() (model.Project, error) { return s.ProjectByName(ctx, "work") },
		func() (model.Project, error) {
			all, err := s.Projects(ctx)
			if err != nil {
				return model.Project{}, err
			}
			return all[0], nil
		},
	} {
		if got, err := get(); err != nil || got.AgentSession != model.SessionSame {
			t.Fatalf("session = %q (%v), want same", got.AgentSession, err)
		}
	}
	// Anything unknown is stored as separate session (the default).
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", model.AccessFull, "bogus"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProjectByID(ctx, project.ID); got.AgentSession != model.SessionSeparate {
		t.Fatalf("session after bogus = %q, want separate", got.AgentSession)
	}
}

func TestProjectAgentSessionLookup(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	dirA, dirB := t.TempDir(), t.TempDir()
	p1, err := s.CreateProject(ctx, "Alpha")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := s.CreateProject(ctx, "Beta")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateProjectSettings(ctx, p1.ID, dirA, "", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateProjectSettings(ctx, p2.ID, dirA, "", model.AccessFull, model.SessionSame); err != nil {
		t.Fatal(err)
	}
	t1 := model.Task{ProjectID: p1.ID, Title: "First", Status: model.StatusInProgress}
	t2 := model.Task{ProjectID: p1.ID, Title: "Second", Status: model.StatusInProgress}
	tOther := model.Task{ProjectID: p2.ID, Title: "Other project", Status: model.StatusInProgress}
	for _, task := range []*model.Task{&t1, &t2, &tOther} {
		if err := s.CreateTask(ctx, task, nil); err != nil {
			t.Fatal(err)
		}
	}

	// No prior runs -> empty.
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "claude", dirA, 0); err != nil || sid != "" || active != 0 {
		t.Fatalf("empty lookup = %q, %d, %v", sid, active, err)
	}

	// Record a finished run on task 1 with claude.
	r1, err := s.StartAgentRun(ctx, t1.ID, "claude", func(int64) string { return "r1.log" })
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentRunSession(ctx, r1.ID, "sess-1"); err != nil {
		t.Fatal(err)
	}
	// While active, another run sees activeRunID instead of reusing the in-flight session.
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "claude", dirA, 999); err != nil || sid != "" || active != r1.ID {
		t.Fatalf("while active = %q, %d, %v; want active=%d", sid, active, err, r1.ID)
	}
	if err := s.FinishAgentRun(ctx, r1.ID, model.AgentNeedsReview, "ok", "", nil); err != nil {
		t.Fatal(err)
	}

	// Once finished, lookup finds sess-1 for p1 + claude + dirA,
	// and ignores different agents, projects, or workdirs.
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "claude", dirA, 999); err != nil || sid != "sess-1" || active != 0 {
		t.Fatalf("lookup = %q, %d, %v; want sess-1", sid, active, err)
	}
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "codex", dirA, 999); err != nil || sid != "" || active != 0 {
		t.Fatalf("other agent = %q, %d, %v; want empty", sid, active, err)
	}
	if sid, active, err := s.ProjectAgentSession(ctx, p2.ID, "claude", dirA, 999); err != nil || sid != "" || active != 0 {
		t.Fatalf("other project = %q, %d, %v; want empty", sid, active, err)
	}
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "claude", dirB, 999); err != nil || sid != "" || active != 0 {
		t.Fatalf("other workdir = %q, %d, %v; want empty", sid, active, err)
	}

	// Newer finished run's session ID wins.
	r2, err := s.StartAgentRun(ctx, t2.ID, "claude", func(int64) string { return "r2.log" })
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetAgentRunSession(ctx, r2.ID, "sess-2"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishAgentRun(ctx, r2.ID, model.AgentNeedsReview, "ok", "", nil); err != nil {
		t.Fatal(err)
	}
	if sid, active, err := s.ProjectAgentSession(ctx, p1.ID, "claude", dirA, 999); err != nil || sid != "sess-2" || active != 0 {
		t.Fatalf("latest lookup = %q, %d, %v; want sess-2", sid, active, err)
	}
}
