package model

import (
	"strings"
	"time"
)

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
	// TaskCount counts all the project's tasks, done ones too.
	TaskCount int `json:"task_count"`
	// SourcePath is the absolute folder holding the project's source code,
	// where an AI agent should work. Empty when not set.
	SourcePath string `json:"source_path,omitempty"`
	// AgentRules are instructions an AI agent must follow when working on
	// the project's tasks.
	AgentRules string `json:"agent_rules,omitempty"`
	// AgentAccess is how much an AI agent may do unasked on the project's
	// tasks: AccessFull (the default) or AccessGuarded.
	AgentAccess AgentAccess `json:"agent_access"`
}

// AgentAccess is the permission level agents run with.
type AgentAccess string

const (
	// AccessFull runs agents without permission prompts or a sandbox, so
	// they can run any command and change any file the user can.
	AccessFull AgentAccess = "full"
	// AccessGuarded lets agents work on their own but blocks risky actions:
	// Claude's auto permission mode, Codex's workspace-write sandbox.
	AccessGuarded AgentAccess = "guarded"
)

// ParseAgentAccess reads a stored or typed access level; anything but
// "guarded" is full access, the default.
func ParseAgentAccess(s string) AgentAccess {
	if AgentAccess(s) == AccessGuarded {
		return AccessGuarded
	}
	return AccessFull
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
	// Attachments are the files attached to the task, oldest first.
	Attachments []Attachment `json:"attachments,omitempty"`
	// PendingAgent is the agent queued to start once the task is started,
	// giving the user a chance to edit the task first. Empty when none.
	PendingAgent string `json:"pending_agent,omitempty"`
	// AgentRun is the task's most recent AI agent run, if any.
	AgentRun *AgentRun `json:"agent_run,omitempty"`
}

// Attachment is a file attached to a task. tickbox keeps its own copy of
// the file, at Path, so the original can be moved or deleted.
type Attachment struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	Mime      string    `json:"mime"`
	CreatedAt time.Time `json:"created_at"`
}

// IsImage reports whether the attachment is a picture that can be shown.
func (a Attachment) IsImage() bool { return strings.HasPrefix(a.Mime, "image/") }

// IsText reports whether the attachment is plain text that can be read.
func (a Attachment) IsText() bool {
	if strings.HasPrefix(a.Mime, "text/") {
		return true
	}
	switch a.Mime {
	case "application/json", "application/xml", "application/javascript", "application/x-yaml", "application/toml", "application/x-sh":
		return true
	}
	return false
}

// AgentStatus is where an AI agent run is in its life.
type AgentStatus string

const (
	AgentStarting    AgentStatus = "starting"
	AgentRunning     AgentStatus = "running"
	AgentNeedsReview AgentStatus = "needs_review"
	AgentFailed      AgentStatus = "failed"
	AgentCancelled   AgentStatus = "cancelled"
)

// Active reports whether the run hasn't finished yet.
func (s AgentStatus) Active() bool { return s == AgentStarting || s == AgentRunning }

// AgentRun is one AI agent working on a task.
type AgentRun struct {
	ID        int64       `json:"id"`
	TaskID    int64       `json:"task_id"`
	Agent     string      `json:"agent"`
	Status    AgentStatus `json:"status"`
	PID       int         `json:"pid,omitempty"`
	Workdir   string      `json:"workdir"`
	LogPath   string      `json:"log_path"`
	Summary   string      `json:"summary,omitempty"`
	Error     string      `json:"error,omitempty"`
	ExitCode  *int        `json:"exit_code,omitempty"`
	StartedAt time.Time   `json:"started_at"`
	EndedAt   *time.Time  `json:"ended_at,omitempty"`
	// SessionID is the agent's own conversation ID, used to resume it.
	SessionID string `json:"session_id,omitempty"`
	// ResumedFrom is the run this one continues, or 0 for a fresh start.
	ResumedFrom int64 `json:"resumed_from,omitempty"`
	// Resumable is set when the run was stopped or failed part way and
	// its agent session can be continued where it left off.
	Resumable bool `json:"resumable,omitempty"`
}

// CanResume reports whether the run ended early (stopped or interrupted)
// and its agent's session can be continued.
func (r AgentRun) CanResume() bool {
	return r.SessionID != "" && (r.Status == AgentCancelled || r.Status == AgentFailed)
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
	out.Attachments = append([]Attachment(nil), t.Attachments...)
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
	if t.AgentRun != nil {
		run := *t.AgentRun
		out.AgentRun = &run
	}
	return out
}

// ParseChecklist moves "- [ ] item" and "- [x] item" lines out of notes and
// into subtasks, returning the subtasks and the remaining notes.
func ParseChecklist(notes string) ([]Subtask, string) {
	lines := strings.Split(notes, "\n")
	var subs []Subtask
	var remaining []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "- [ ] ") {
			subs = append(subs, Subtask{Title: strings.TrimSpace(trimmed[6:])})
			continue
		}
		if strings.HasPrefix(lower, "- [x] ") {
			subs = append(subs, Subtask{Title: strings.TrimSpace(trimmed[6:]), Done: true})
			continue
		}
		remaining = append(remaining, line)
	}
	if len(remaining) == 0 {
		remaining = []string{""}
	}
	return subs, strings.Join(remaining, "\n")
}

// FormatChecklist writes a task's subtasks back into its notes as checklist
// lines ("- [ ] item", "- [x] item"), the form ParseChecklist reads, so a
// task can be edited as one text and saved without losing its subtasks.
func FormatChecklist(notes string, subtasks []Subtask) string {
	lines := make([]string, 0, len(subtasks)+1)
	if notes = strings.TrimRight(notes, "\n "); notes != "" {
		lines = append(lines, notes)
	}
	for _, sub := range subtasks {
		box := "- [ ] "
		if sub.Done {
			box = "- [x] "
		}
		lines = append(lines, box+sub.Title)
	}
	return strings.Join(lines, "\n")
}
