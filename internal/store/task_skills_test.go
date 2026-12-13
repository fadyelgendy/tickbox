package store

import (
	"context"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestTaskSkills(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := model.Task{Title: "UI", ProjectName: "p", Status: model.StatusTodo, Skills: []string{"frontend-engineer", "/review"}}
	if err := s.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got.Skills, ",") != "frontend-engineer,review" {
		t.Fatalf("skills = %v", got.Skills)
	}
	if err := s.SetTaskSkills(ctx, task.ID, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Task(ctx, task.ID)
	if len(got.Skills) != 0 {
		t.Fatalf("skills not cleared: %v", got.Skills)
	}
}
