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

	source, err := s.UpdateProjectSettings(ctx, project.ID, dir+"/./", "  Run the tests.\nNever push to main.  ", model.AccessFull)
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
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "  ", "", model.AccessFull); err != nil {
		t.Fatalf("clearing settings error = %v", err)
	}
	if got, _ := s.ProjectByName(ctx, "Work"); got.SourcePath != "" || got.AgentRules != "" {
		t.Fatalf("project after clearing = %+v", got)
	}

	if _, err := s.UpdateProjectSettings(ctx, 999, dir, "", model.AccessFull); err == nil {
		t.Fatal("updating a missing project succeeded")
	}
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", strings.Repeat("x", MaxAgentRules+1), model.AccessFull); err == nil {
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
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", model.AccessGuarded); err != nil {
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
	if _, err := s.UpdateProjectSettings(ctx, project.ID, "", "", "bogus"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ProjectByID(ctx, project.ID); got.AgentAccess != model.AccessFull {
		t.Fatalf("access after bogus = %q, want full", got.AgentAccess)
	}
}
