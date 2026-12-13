package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func writeSkill(t *testing.T, dir, folder, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, folder), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, folder, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsDiscovery(t *testing.T) {
	home := t.TempDir()
	project := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	old := homeDir
	homeDir = func() (string, error) { return home, nil }
	defer func() { homeDir = old }()

	writeSkill(t, filepath.Join(home, ".claude", "skills"), "frontend-engineer", "---\nname: frontend-engineer\ndescription: \"Builds UI\"\n---\nbody")
	writeSkill(t, filepath.Join(home, ".agents", "skills"), "frontend-engineer", "---\nname: frontend-engineer\n---\n")
	writeSkill(t, filepath.Join(home, ".agents", "skills"), "folded", "---\nname: folded\ndescription: >\n  Line one\n  line two\n---\n")
	writeSkill(t, filepath.Join(project, ".claude", "skills"), "local", "no front matter")
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	skills := Skills(project)
	if len(skills) != 3 {
		t.Fatalf("got %d skills: %+v", len(skills), skills)
	}
	if skills[0].Name != "folded" || skills[0].Description != "Line one line two" {
		t.Errorf("folded = %+v", skills[0])
	}
	fe := skills[1]
	if fe.Name != "frontend-engineer" || fe.Description != "Builds UI" || len(fe.Agents) != 2 || fe.Scope != "user" {
		t.Errorf("frontend-engineer = %+v", fe)
	}
	if skills[2].Name != "local" || skills[2].Scope != "project" {
		t.Errorf("local = %+v", skills[2])
	}

	task := model.Task{ID: 3, Title: "UI", Skills: []string{"frontend-engineer", "missing"}}
	prompt := PromptFor(task, model.Project{Name: "p", SourcePath: project}, model.AgentSettings{})
	if !strings.Contains(prompt, "- frontend-engineer: Builds UI ("+fe.Path+")") {
		t.Errorf("prompt lacks the skill:\n%s", prompt)
	}
	if !strings.Contains(prompt, "- missing (tickbox couldn't find it installed") {
		t.Errorf("prompt lacks the missing skill:\n%s", prompt)
	}
	if dirs := skillDirs(task.Skills, project); len(dirs) != 1 || dirs[0] != filepath.Dir(fe.Path) {
		t.Errorf("skillDirs = %v", dirs)
	}
}

func TestNormalizeSkills(t *testing.T) {
	got := model.NormalizeSkills([]string{" /a ", "$b", "A", "", "c"})
	if strings.Join(got, ",") != "a,b,c" {
		t.Errorf("got %v", got)
	}
}
