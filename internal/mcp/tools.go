package mcp

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/fadyelgendy/tickbox/internal/dateparse"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

type tool struct {
	Name        string
	Description string
	Schema      map[string]any
	Run         func(ctx context.Context, args json.RawMessage) (any, error)
}

// Schema helpers.
func object(required []string, props map[string]any) map[string]any {
	schema := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func str(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func integer(description string) map[string]any {
	return map[string]any{"type": "integer", "description": description}
}

func enum(description string, values ...string) map[string]any {
	return map[string]any{"type": "string", "description": description, "enum": values}
}

const projectArg = "Project name (case-insensitive) or numeric ID."

func (s *Server) toolList() []tool {
	return append([]tool{
		{
			Name:        "list_projects",
			Description: "List projects with their open task count, source folder, and whether they have agent rules.",
			Schema:      object(nil, map[string]any{}),
			Run:         s.listProjects,
		},
		{
			Name:        "get_project",
			Description: "Get one project, including its source folder (source_path) and the rules agents must follow (agent_rules).",
			Schema:      object([]string{"project"}, map[string]any{"project": str(projectArg)}),
			Run:         s.getProject,
		},
		{
			Name:        "list_tasks",
			Description: "List tasks, open ones by default. Returns summaries; call get_task for notes and subtasks.",
			Schema: object(nil, map[string]any{
				"project": str(projectArg),
				"status":  enum(`Which tasks to list (default "open": todo and in_progress).`, "open", "todo", "in_progress", "done", "all"),
				"tag":     str("Only tasks with this tag, without the #."),
				"query":   str("Words to search for in titles, notes and tags."),
				"limit":   integer("Most tasks to return (default 50, max 500)."),
			}),
			Run: s.listTasks,
		},
		{
			Name:        "get_task",
			Description: "Get a task with its notes, subtasks and tags, plus its project's source_path and agent_rules. Call this before working on a task.",
			Schema:      object([]string{"id"}, map[string]any{"id": integer("Task ID.")}),
			Run:         s.getTask,
		},
		{
			Name:        "create_task",
			Description: "Create a task in an existing project (the first project if none is given).",
			Schema: object([]string{"title"}, map[string]any{
				"title":    str("Task title."),
				"project":  str(projectArg + " Defaults to the first project."),
				"notes":    str("Details. Lines like \"- [ ] step\" become subtasks."),
				"priority": enum("Priority (default none).", "none", "low", "medium", "high"),
				"due":      str(`Due date in natural language, e.g. "today 5pm", "fri", "in 3d", "dec 20".`),
				"tags":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Tag names, without the #."},
				"skills":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Agent skill names (e.g. frontend-engineer) the agent working on the task should use."},
			}),
			Run: s.createTask,
		},
		{
			Name:        "set_task_status",
			Description: "Set a task's status.",
			Schema: object([]string{"id", "status"}, map[string]any{
				"id":     integer("Task ID."),
				"status": enum("New status.", "todo", "in_progress", "done"),
			}),
			Run: s.setTaskStatus,
		},
		{
			Name:        "append_task_note",
			Description: "Add text to the end of a task's notes, e.g. a summary of the work done.",
			Schema: object([]string{"id", "text"}, map[string]any{
				"id":   integer("Task ID."),
				"text": str("Text to append."),
			}),
			Run: s.appendTaskNote,
		},
		{
			Name:        "add_subtask",
			Description: "Add a subtask to the end of a task's checklist.",
			Schema: object([]string{"task_id", "title"}, map[string]any{
				"task_id": integer("Task ID."),
				"title":   str("Subtask title."),
			}),
			Run: s.addSubtask,
		},
		{
			Name:        "set_subtask_done",
			Description: "Tick or untick a subtask. Ticking the last open subtask marks the task done, or, while an agent is running on it, once the agent finishes.",
			Schema: object([]string{"task_id", "subtask_id", "done"}, map[string]any{
				"task_id":    integer("Task ID."),
				"subtask_id": integer("Subtask ID, from get_task."),
				"done":       map[string]any{"type": "boolean", "description": "true to tick, false to untick."},
			}),
			Run: s.setSubtaskDone,
		},
		{
			Name:        "read_attachment",
			Description: "Read a file attached to a task: text files come back as text, images as images. Attachment IDs and paths are listed by get_task.",
			Schema: object([]string{"attachment_id"}, map[string]any{
				"attachment_id": integer("Attachment ID, from get_task."),
			}),
			Run: s.readAttachment,
		},
	}, s.questionTools()...)
}

func decode(args json.RawMessage, into any) error {
	dec := json.NewDecoder(strings.NewReader(string(args)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

// Output shapes.

type projectOut struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	OpenTasks  int    `json:"open_tasks"`
	SourcePath string `json:"source_path"`
	AgentRules string `json:"agent_rules,omitempty"`
	HasRules   bool   `json:"has_agent_rules"`
}

func toProjectOut(p model.Project, withRules bool) projectOut {
	out := projectOut{ID: p.ID, Name: p.Name, OpenTasks: p.OpenCount, SourcePath: p.SourcePath, HasRules: p.AgentRules != ""}
	if withRules {
		out.AgentRules = p.AgentRules
	}
	return out
}

type subtaskOut struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type attachmentOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mime string `json:"mime"`
}

type taskOut struct {
	ID       int64    `json:"id"`
	Title    string   `json:"title"`
	Project  string   `json:"project"`
	Status   string   `json:"status"`
	Priority string   `json:"priority"`
	Due      string   `json:"due,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	// Skills are agent skills the user picked for the task; load and
	// follow them when working on it.
	Skills   []string     `json:"skills,omitempty"`
	Notes    string       `json:"notes,omitempty"`
	Subtasks []subtaskOut `json:"subtasks,omitempty"`
	// Attachments are files attached to the task; read them at path or
	// with read_attachment.
	Attachments []attachmentOut `json:"attachments,omitempty"`
	Completed   string          `json:"completed_at,omitempty"`
}

var priorityNames = []string{"none", "low", "medium", "high"}

func toTaskOut(t model.Task, full bool) taskOut {
	out := taskOut{ID: t.ID, Title: t.Title, Project: t.ProjectName, Status: string(t.Status), Priority: priorityNames[clampPriority(t.Priority)]}
	if t.DueAt != nil {
		out.Due = t.DueAt.Local().Format(time.RFC3339)
	}
	if t.CompletedAt != nil {
		out.Completed = t.CompletedAt.Local().Format(time.RFC3339)
	}
	for _, tag := range t.Tags {
		out.Tags = append(out.Tags, tag.Name)
	}
	if full {
		out.Skills = t.Skills
		out.Notes = t.Notes
		for _, sub := range t.Subtasks {
			out.Subtasks = append(out.Subtasks, subtaskOut{ID: sub.ID, Title: sub.Title, Done: sub.Done})
		}
		for _, a := range t.Attachments {
			out.Attachments = append(out.Attachments, attachmentOut{ID: a.ID, Name: a.Name, Path: a.Path, Size: a.Size, Mime: a.Mime})
		}
	}
	return out
}

func clampPriority(p model.Priority) int {
	return min(max(int(p), 0), len(priorityNames)-1)
}

// resolveProject finds a project by numeric ID or by name.
func (s *Server) resolveProject(ctx context.Context, ref string) (model.Project, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return model.Project{}, errors.New("project is required")
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		if p, err := s.store.ProjectByID(ctx, id); err == nil {
			return p, nil
		}
	}
	p, err := s.store.ProjectByName(ctx, ref)
	if errors.Is(err, sql.ErrNoRows) {
		names, _ := s.projectNames(ctx)
		return model.Project{}, fmt.Errorf("no project %q (projects: %s)", ref, strings.Join(names, ", "))
	}
	if err != nil {
		return model.Project{}, err
	}
	// ProjectByName doesn't count tasks; ProjectByID does.
	return s.store.ProjectByID(ctx, p.ID)
}

func (s *Server) projectNames(ctx context.Context) ([]string, error) {
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(projects))
	for i, p := range projects {
		names[i] = p.Name
	}
	return names, nil
}

// Tool handlers.

func (s *Server) listProjects(ctx context.Context, args json.RawMessage) (any, error) {
	if err := decode(args, &struct{}{}); err != nil {
		return nil, err
	}
	projects, err := s.store.Projects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]projectOut, len(projects))
	for i, p := range projects {
		out[i] = toProjectOut(p, false)
	}
	return map[string]any{"projects": out}, nil
}

func (s *Server) getProject(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		Project string `json:"project"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	p, err := s.resolveProject(ctx, in.Project)
	if err != nil {
		return nil, err
	}
	return toProjectOut(p, true), nil
}

func (s *Server) listTasks(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		Project string `json:"project"`
		Status  string `json:"status"`
		Tag     string `json:"tag"`
		Query   string `json:"query"`
		Limit   int    `json:"limit"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	filter := store.TaskFilter{Tag: in.Tag, Query: in.Query, View: store.ViewAll}
	if strings.TrimSpace(in.Project) != "" {
		p, err := s.resolveProject(ctx, in.Project)
		if err != nil {
			return nil, err
		}
		filter.ProjectID = &p.ID
	}
	var keep func(model.Task) bool
	switch in.Status {
	case "", "open":
		filter.HideDone = true
	case "todo", "in_progress":
		filter.HideDone = true
		status := model.Status(in.Status)
		keep = func(t model.Task) bool { return t.Status == status }
	case "done":
		filter.View = store.ViewDone
	case "all":
	default:
		return nil, fmt.Errorf("unknown status %q", in.Status)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 500)

	tasks, err := s.store.Tasks(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := []taskOut{}
	total := 0
	for _, t := range tasks {
		if keep != nil && !keep(t) {
			continue
		}
		total++
		if len(out) < limit {
			out = append(out, toTaskOut(t, false))
		}
	}
	return map[string]any{"tasks": out, "total": total}, nil
}

func (s *Server) getTask(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		ID int64 `json:"id"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	t, err := s.store.TaskOrNotFound(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := s.store.ProjectByID(ctx, t.ProjectID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"task":    toTaskOut(t, true),
		"project": toProjectOut(p, true),
	}, nil
}

func (s *Server) createTask(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		Title    string   `json:"title"`
		Project  string   `json:"project"`
		Notes    string   `json:"notes"`
		Priority string   `json:"priority"`
		Due      string   `json:"due"`
		Tags     []string `json:"tags"`
		Skills   []string `json:"skills"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, errors.New("title is required")
	}
	project := in.Project
	if strings.TrimSpace(project) == "" {
		id, err := s.store.DefaultProject(ctx)
		if err != nil {
			return nil, err
		}
		project = strconv.FormatInt(id, 10)
	}
	p, err := s.resolveProject(ctx, project)
	if err != nil {
		return nil, err
	}
	priority := 0
	if in.Priority != "" {
		priority = -1
		for i, name := range priorityNames {
			if strings.EqualFold(in.Priority, name) {
				priority = i
			}
		}
		if priority < 0 {
			return nil, fmt.Errorf("unknown priority %q", in.Priority)
		}
	}
	due, err := dateparse.Parse(time.Now(), in.Due)
	if err != nil {
		return nil, fmt.Errorf("can't read due date %q: %w", in.Due, err)
	}
	subtasks, notes := model.ParseChecklist(in.Notes)
	notes = strings.TrimSpace(notes)
	tags := make([]string, 0, len(in.Tags))
	for _, tag := range in.Tags {
		if tag = strings.TrimPrefix(strings.TrimSpace(tag), "#"); tag != "" {
			tags = append(tags, tag)
		}
	}
	task := model.Task{
		ProjectID: p.ID,
		Title:     strings.TrimSpace(in.Title),
		Notes:     notes,
		Priority:  model.Priority(priority),
		Status:    model.StatusTodo,
		DueAt:     due,
		Subtasks:  subtasks,
		Skills:    model.NormalizeSkills(in.Skills),
	}
	if err := s.store.CreateTask(ctx, &task, tags); err != nil {
		return nil, err
	}
	created, err := s.store.Task(ctx, task.ID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"task": toTaskOut(created, true)}, nil
}

func (s *Server) setTaskStatus(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	status := model.Status(in.Status)
	switch status {
	case model.StatusTodo, model.StatusInProgress, model.StatusDone:
	default:
		return nil, fmt.Errorf("unknown status %q (use todo, in_progress or done)", in.Status)
	}
	if _, err := s.store.TaskOrNotFound(ctx, in.ID); err != nil {
		return nil, err
	}
	// A task is done only once its agent has finished: tickbox completes it
	// when the run ends, so an agent can't mark its own task done mid-run.
	if status == model.StatusDone {
		busy, err := s.store.AgentActive(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		if busy {
			return nil, fmt.Errorf("task %d has an agent still running on it; it is marked done when the agent finishes, not before", in.ID)
		}
	}
	if err := s.store.SetStatus(ctx, in.ID, status); err != nil {
		return nil, err
	}
	return map[string]any{"id": in.ID, "status": status}, nil
}

func (s *Server) appendTaskNote(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	if err := s.store.AppendNote(ctx, in.ID, in.Text); err != nil {
		return nil, err
	}
	return map[string]any{"id": in.ID, "appended": true}, nil
}

func (s *Server) addSubtask(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		TaskID int64  `json:"task_id"`
		Title  string `json:"title"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	sub, err := s.store.AddSubtask(ctx, in.TaskID, in.Title)
	if err != nil {
		return nil, err
	}
	return subtaskOut{ID: sub.ID, Title: sub.Title, Done: sub.Done}, nil
}

func (s *Server) setSubtaskDone(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		TaskID    int64 `json:"task_id"`
		SubtaskID int64 `json:"subtask_id"`
		Done      bool  `json:"done"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	completed, err := s.store.SetSubtaskDone(ctx, in.TaskID, in.SubtaskID, in.Done)
	if err != nil {
		return nil, err
	}
	return map[string]any{"task_id": in.TaskID, "subtask_id": in.SubtaskID, "done": in.Done, "task_done": completed}, nil
}

// Limits on what read_attachment returns in one result.
const (
	maxAttachmentText  = 256 << 10
	maxAttachmentImage = 5 << 20
)

func (s *Server) readAttachment(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		AttachmentID int64 `json:"attachment_id"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	a, err := s.store.Attachment(ctx, in.AttachmentID)
	if err != nil {
		return nil, err
	}
	meta := attachmentOut{ID: a.ID, Name: a.Name, Path: a.Path, Size: a.Size, Mime: a.Mime}
	header, _ := json.Marshal(meta)
	switch {
	case a.IsText():
		data, err := readPrefix(a.Path, maxAttachmentText)
		if err != nil {
			return nil, err
		}
		text := string(data)
		if a.Size > int64(len(data)) {
			text += fmt.Sprintf("\n\n[truncated: showing the first %d of %d bytes; read the rest at %s]", len(data), a.Size, a.Path)
		}
		return rawContent{{"type": "text", "text": string(header)}, {"type": "text", "text": text}}, nil
	case a.IsImage() && a.Mime != "image/svg+xml" && a.Size <= maxAttachmentImage:
		data, err := os.ReadFile(a.Path)
		if err != nil {
			return nil, err
		}
		return rawContent{
			{"type": "text", "text": string(header)},
			{"type": "image", "data": base64.StdEncoding.EncodeToString(data), "mimeType": a.Mime},
		}, nil
	}
	return map[string]any{
		"attachment": meta,
		"note":       "This file can't be shown inline; open it at path with a suitable tool.",
	}, nil
}

func readPrefix(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}
