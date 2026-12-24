package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// A task due late today or early tomorrow, local time, counts for that local
// day even when it falls on another day in UTC.
func TestDueCountsUseLocalDays(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	ctx := context.Background()
	project, err := s.CreateProject(ctx, "Local days")
	if err != nil {
		t.Fatal(err)
	}
	before, err := Counters(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	day := func(offset, hour, minute int) *time.Time {
		d := time.Date(now.Year(), now.Month(), now.Day()+offset, hour, minute, 0, 0, time.Local)
		return &d
	}
	for title, due := range map[string]*time.Time{
		"last thing yesterday": day(-1, 23, 59),
		"first thing today":    day(0, 0, 1),
		"last thing today":     day(0, 23, 59),
		"first thing tomorrow": day(1, 0, 1),
	} {
		task := model.Task{ProjectID: project.ID, Title: title, Status: model.StatusTodo, DueAt: due}
		if err := s.CreateTask(ctx, &task, nil); err != nil {
			t.Fatal(err)
		}
	}
	after, err := Counters(ctx, s)
	if err != nil {
		t.Fatal(err)
	}
	got := [3]int{after.Overdue - before.Overdue, after.DueToday - before.DueToday, after.Upcoming - before.Upcoming}
	if want := [3]int{1, 2, 1}; got != want {
		t.Fatalf("overdue, due today, upcoming = %v, want %v", got, want)
	}
}
