package model

import "time"

type Priority int

const (
	PriorityNone Priority = iota
	PriorityLow
	PriorityMedium
	PriorityHigh
)

type Status string

const (
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
)

type Project struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	OpenCount int       `json:"open_count"`
}

type Tag struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Subtask struct {
	ID       int64  `json:"id"`
	TaskID   int64  `json:"task_id"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
	Position int    `json:"position"`
}

type Task struct {
	ID          int64      `json:"id"`
	ProjectID   int64      `json:"project_id"`
	ProjectName string     `json:"project_name,omitempty"`
	Title       string     `json:"title"`
	Notes       string     `json:"notes"`
	Priority    Priority   `json:"priority"`
	Status      Status     `json:"status"`
	DueAt       *time.Time `json:"due_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CompletedAt *time.Time `json:"completed_at"`
	Tags        []Tag      `json:"tags,omitempty"`
	Subtasks    []Subtask  `json:"subtasks,omitempty"`
	// TimeEntries holds every work session on the task, oldest first.
	TimeEntries []TimeEntry `json:"time_entries,omitempty"`
}

// TimeEntry is one work session on a task. EndedAt is nil while it runs.
type TimeEntry struct {
	ID        int64      `json:"id"`
	TaskID    int64      `json:"task_id"`
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`
}

// Duration is the session's length, measured up to now if it is running.
func (e TimeEntry) Duration(now time.Time) time.Duration {
	end := now
	if e.EndedAt != nil {
		end = *e.EndedAt
	}
	if end.Before(e.StartedAt) {
		return 0
	}
	return end.Sub(e.StartedAt)
}

// Running returns the task's running session, if any.
func (t Task) Running() *TimeEntry {
	for i := range t.TimeEntries {
		if t.TimeEntries[i].EndedAt == nil {
			return &t.TimeEntries[i]
		}
	}
	return nil
}

// TrackedTime is the total time spent on the task, including a running session.
func (t Task) TrackedTime(now time.Time) time.Duration {
	var total time.Duration
	for _, e := range t.TimeEntries {
		total += e.Duration(now)
	}
	return total
}

func (t Task) Clone() Task {
	out := t
	if t.DueAt != nil {
		v := *t.DueAt
		out.DueAt = &v
	}
	if t.CompletedAt != nil {
		v := *t.CompletedAt
		out.CompletedAt = &v
	}
	out.Tags = append([]Tag(nil), t.Tags...)
	out.Subtasks = append([]Subtask(nil), t.Subtasks...)
	out.TimeEntries = make([]TimeEntry, len(t.TimeEntries))
	for i, e := range t.TimeEntries {
		out.TimeEntries[i] = e
		if e.EndedAt != nil {
			v := *e.EndedAt
			out.TimeEntries[i].EndedAt = &v
		}
	}
	if len(out.TimeEntries) == 0 {
		out.TimeEntries = nil
	}
	return out
}
