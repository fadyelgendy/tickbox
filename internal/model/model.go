package model

import (
	"errors"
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
	// AgentSession controls whether tasks run in separate agent sessions
	// (SessionSeparate, the default) or reuse one session per agent (SessionSame).
	AgentSession AgentSession `json:"agent_session"`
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

// AgentSession controls how agent sessions are managed across tasks in a project.
type AgentSession string

const (
	// SessionSeparate starts a fresh agent session for each task (the default),
	// preventing context from earlier tasks from poisoning later ones.
	SessionSeparate AgentSession = "separate"
	// SessionSame reuses the project's existing agent session across tasks so
	// the agent keeps prior conversation context and decisions.
	SessionSame AgentSession = "same"
)

// ParseAgentSession reads a stored or typed session mode; anything but
// "same" is separate sessions, the default.
func ParseAgentSession(s string) AgentSession {
	if AgentSession(s) == SessionSame {
		return SessionSame
	}
	return SessionSeparate
}

// AgentSettings stores per-agent overrides configured from the Agents
// screen. Empty fields defer to the agent CLI's own defaults.
type AgentSettings struct {
	AgentID      string `json:"agent_id"`
	Enabled      bool   `json:"enabled"`
	BinaryPath   string `json:"binary_path,omitempty"`
	Model        string `json:"model,omitempty"`
	Effort       string `json:"effort,omitempty"`
	ExtraArgs    string `json:"extra_args,omitempty"`
	Instructions string `json:"instructions,omitempty"`
}

// DefaultAgentSettings returns the default settings for an agent: enabled
// with all CLI options left at their defaults.
func DefaultAgentSettings(agentID string) AgentSettings {
	return AgentSettings{AgentID: agentID, Enabled: true}
}

// IsDefault reports whether the settings have no overrides from defaults.
func (s AgentSettings) IsDefault() bool {
	return s.Enabled &&
		strings.TrimSpace(s.BinaryPath) == "" &&
		strings.TrimSpace(s.Model) == "" &&
		strings.TrimSpace(s.Effort) == "" &&
		strings.TrimSpace(s.ExtraArgs) == "" &&
		strings.TrimSpace(s.Instructions) == ""
}

// NormalizeAgentEffort normalizes a reasoning/effort level and reports
// whether it is valid. Empty means the agent CLI's default.
func NormalizeAgentEffort(s string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return "", true
	case "low", "medium", "high", "xhigh", "max":
		return strings.ToLower(strings.TrimSpace(s)), true
	default:
		return "", false
	}
}

// SplitCLIArgs splits a string of extra CLI flags into arguments using
// shell-like quoting (single quotes, double quotes, and backslash escapes).
func SplitCLIArgs(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var args []string
	var cur strings.Builder
	inToken := false
	var quote rune
	escaped := false
	for _, r := range raw {
		if escaped {
			cur.WriteRune(r)
			inToken = true
			escaped = false
			continue
		}
		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			continue
		}
		if quote == '"' {
			switch r {
			case '"':
				quote = 0
			case '\\':
				escaped = true
			default:
				cur.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\\':
			escaped = true
			inToken = true
		case '\'', '"':
			quote = r
			inToken = true
		case ' ', '\t', '\n', '\r':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}
	if escaped {
		return nil, errors.New("extra flags end with a trailing backslash")
	}
	if quote != 0 {
		return nil, errors.New("extra flags have an unclosed quote")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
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
	// Skills are the agent skills (by name, like "frontend-engineer") the
	// user picked for the agent working on the task to use.
	Skills []string `json:"skills,omitempty"`
	// AgentRun is the task's most recent AI agent run, if any.
	AgentRun *AgentRun `json:"agent_run,omitempty"`
	// Question is the oldest question an agent working on the task is
	// waiting for the user to answer, if any.
	Question *AgentQuestion `json:"question,omitempty"`
}

// QuestionKind is what an agent asks of the user.
type QuestionKind string

const (
	// QuestionAsk is a question, answered with one of its options or
	// free text.
	QuestionAsk QuestionKind = "question"
	// QuestionApproval asks the user to allow or deny an action the agent
	// wants to take, such as running a command.
	QuestionApproval QuestionKind = "approval"
)

// Answers to an approval request.
const (
	AnswerAllow = "Allow"
	AnswerDeny  = "Deny"
)

// QuestionStatus is where a question stands.
type QuestionStatus string

const (
	QuestionPending   QuestionStatus = "pending"
	QuestionAnswered  QuestionStatus = "answered"
	QuestionCancelled QuestionStatus = "cancelled" // the agent stopped waiting
)

// AgentQuestion is something an agent working on a task needs from the
// user: an answer to a question, a choice between options, or an approval.
// The agent waits until the user answers it.
type AgentQuestion struct {
	ID       int64          `json:"id"`
	TaskID   int64          `json:"task_id"`
	RunID    int64          `json:"run_id,omitempty"` // 0 when asked outside a tickbox run
	Agent    string         `json:"agent,omitempty"`  // the run's agent, if any
	Kind     QuestionKind   `json:"kind"`
	Question string         `json:"question"`
	Detail   string         `json:"detail,omitempty"` // context, or the action to approve
	Options  []string       `json:"options,omitempty"`
	Status   QuestionStatus `json:"status"`
	Answer   string         `json:"answer,omitempty"`
	// AllowText is set when the user may answer in their own words rather
	// than only pick an option.
	AllowText  bool       `json:"allow_text"`
	CreatedAt  time.Time  `json:"created_at"`
	AnsweredAt *time.Time `json:"answered_at,omitempty"`
}

// Choices is what the user can pick from: the options, or Allow and Deny
// for an approval.
func (q AgentQuestion) Choices() []string {
	if q.Kind == QuestionApproval {
		return []string{AnswerAllow, AnswerDeny}
	}
	return q.Options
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
	out.Skills = append([]string(nil), t.Skills...)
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
	if t.Question != nil {
		q := *t.Question
		q.Options = append([]string(nil), q.Options...)
		out.Question = &q
	}
	return out
}

// ParseChecklist moves "- [ ] item" and "- [x] item" lines out of notes and
// into subtasks, returning the subtasks and the remaining notes.
func ParseChecklist(notes string) ([]Subtask, string) {
	lines := strings.Split(notes, "\n")
	var subs []Subtask
	var remaining []string
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			remaining = append(remaining, line)
			continue
		}
		if inFence {
			remaining = append(remaining, line)
			continue
		}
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
	for len(subs) > 0 && len(remaining) > 0 && strings.TrimSpace(remaining[len(remaining)-1]) == "" {
		remaining = remaining[:len(remaining)-1]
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

// NormalizeSkills cleans a list of skill names: trims spaces and a leading
// "/" or "$" (how agents invoke skills), drops blanks and duplicates
// (case-insensitively), keeping the first spelling and order.
func NormalizeSkills(names []string) []string {
	var out []string
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		name = strings.TrimLeft(name, "/$")
		name = strings.TrimSpace(name)
		if name == "" || seen[strings.ToLower(name)] {
			continue
		}
		seen[strings.ToLower(name)] = true
		out = append(out, name)
	}
	return out
}

// ChatRole says who wrote a message in a task's conversation.
type ChatRole string

const (
	ChatUser  ChatRole = "user"
	ChatAgent ChatRole = "agent"
)

// ChatStatus is where an agent's reply in a conversation is.
type ChatStatus string

const (
	ChatPending   ChatStatus = "pending"
	ChatDone      ChatStatus = "done"
	ChatFailed    ChatStatus = "failed"
	ChatCancelled ChatStatus = "cancelled"
)

// ChatMessage is one message in a conversation with an AI agent about a
// task, for planning or discussing it. The agent's replies start pending
// and get their body when the agent answers.
type ChatMessage struct {
	ID        int64      `json:"id"`
	TaskID    int64      `json:"task_id"`
	Role      ChatRole   `json:"role"`
	Agent     string     `json:"agent"`
	Body      string     `json:"body"`
	Status    ChatStatus `json:"status"`
	Error     string     `json:"error,omitempty"`
	SessionID string     `json:"session_id,omitempty"`
	PID       int        `json:"pid,omitempty"`
	LogPath   string     `json:"log_path,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
	// Activity is what a pending reply's agent is doing right now, such as
	// the file it reads; filled in by the apps, not stored.
	Activity string `json:"activity,omitempty"`
}

// Pending reports whether the message is a reply the agent is still writing.
func (m ChatMessage) Pending() bool { return m.Status == ChatPending }
