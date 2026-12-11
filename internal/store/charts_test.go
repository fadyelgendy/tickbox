package store

import (
	"context"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestHomeCharts(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	a := newTimerTask(t, s, "A")
	b := newTimerTask(t, s, "B")
	if err := s.SetStatus(ctx, a.ID, model.StatusDone); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE tasks SET priority=3 WHERE id=?`, b.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	yesterday := time.Date(now.Year(), now.Month(), now.Day(), 23, 0, 0, 0, time.Local).AddDate(0, 0, -1)
	// A session from 23:00 yesterday to 01:00 today is split between them.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?,?,?)`,
		b.ID, timeString(yesterday), timeString(yesterday.Add(2*time.Hour))); err != nil {
		t.Fatal(err)
	}
	// Too old for the charts.
	old := now.AddDate(0, 0, -30)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO time_entries(task_id, started_at, ended_at) VALUES (?,?,?)`,
		b.ID, timeString(old), timeString(old.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}

	charts, err := s.HomeCharts(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(charts.Days) != ChartDays {
		t.Fatalf("got %d days, want %d", len(charts.Days), ChartDays)
	}
	today, prev := charts.Days[ChartDays-1], charts.Days[ChartDays-2]
	if today.Done != 1 || today.Created != 2 {
		t.Errorf("today = %+v, want 1 done and 2 created", today)
	}
	if prev.Tracked != 3600 {
		t.Errorf("yesterday tracked %ds, want 3600", prev.Tracked)
	}
	if today.Tracked != 3600 {
		t.Errorf("today tracked %ds, want 3600", today.Tracked)
	}
	if charts.OpenByPriority != [4]int{0, 0, 0, 1} {
		t.Errorf("open by priority = %v", charts.OpenByPriority)
	}
}
