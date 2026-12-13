package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

type session struct {
	t      *testing.T
	server *Server
	db     *store.Store
	nextID int
}

func newSession(t *testing.T) *session {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "tickbox.db"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// The first project, where create_task puts tasks without a project.
	if _, err := db.CreateProject(context.Background(), "Inbox"); err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	return &session{t: t, server: NewServer(db, "test"), db: db}
}

// exchange sends raw lines and returns the decoded responses.
func (s *session) exchange(lines ...string) []map[string]any {
	s.t.Helper()
	var out strings.Builder
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	if err := s.server.Serve(context.Background(), in, &out); err != nil {
		s.t.Fatalf("Serve() error = %v", err)
	}
	var responses []map[string]any
	scanner := bufio.NewScanner(strings.NewReader(out.String()))
	for scanner.Scan() {
		var resp map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &resp); err != nil {
			s.t.Fatalf("response %q is not JSON: %v", scanner.Text(), err)
		}
		responses = append(responses, resp)
	}
	return responses
}

// call runs a tool and returns its decoded JSON output and error flag.
func (s *session) call(name string, args any) (map[string]any, bool) {
	s.t.Helper()
	s.nextID++
	data, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": s.nextID, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	responses := s.exchange(string(data))
	if len(responses) != 1 {
		s.t.Fatalf("%s: got %d responses, want 1", name, len(responses))
	}
	result, ok := responses[0]["result"].(map[string]any)
	if !ok {
		s.t.Fatalf("%s: no result in %v", name, responses[0])
	}
	content := result["content"].([]any)[0].(map[string]any)
	var value map[string]any
	if err := json.Unmarshal([]byte(content["text"].(string)), &value); err != nil {
		s.t.Fatalf("%s: tool output is not JSON: %v", name, err)
	}
	return value, result["isError"].(bool)
}

func (s *session) mustCall(name string, args any) map[string]any {
	s.t.Helper()
	value, isError := s.call(name, args)
	if isError {
		s.t.Fatalf("%s(%v) failed: %v", name, args, value["error"])
	}
	return value
}

func TestInitializeAndProtocol(t *testing.T) {
	s := newSession(t)
	responses := s.exchange(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		`{"jsonrpc":"2.0","id":"p","method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"bogus"}`,
		`not json`,
		``,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"nope"}}`,
	)
	if len(responses) != 7 {
		t.Fatalf("got %d responses, want 7 (notification and blank line unanswered): %v", len(responses), responses)
	}
	init := responses[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" || init["instructions"] == "" {
		t.Fatalf("initialize = %v", init)
	}
	if v := responses[1]["result"].(map[string]any)["protocolVersion"]; v != supportedVersions[0] {
		t.Fatalf("unknown version answered with %v, want %s", v, supportedVersions[0])
	}
	if responses[2]["id"] != "p" {
		t.Fatalf("ping id = %v, want p", responses[2]["id"])
	}
	tools := responses[3]["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, tool := range tools {
		tool := tool.(map[string]any)
		names[tool["name"].(string)] = true
		if tool["inputSchema"].(map[string]any)["type"] != "object" {
			t.Fatalf("tool %v has no object schema", tool["name"])
		}
	}
	for _, want := range []string{"list_projects", "get_project", "list_tasks", "get_task", "create_task", "set_task_status", "append_task_note", "add_subtask", "set_subtask_done"} {
		if !names[want] {
			t.Errorf("tools/list is missing %s", want)
		}
	}
	for i, code := range map[int]float64{4: codeMethodNotFound, 5: codeParseError, 6: codeInvalidParams} {
		if got := responses[i]["error"].(map[string]any)["code"]; got != code {
			t.Errorf("response %d error code = %v, want %v", i, got, code)
		}
	}
}

func TestAgentWorkflow(t *testing.T) {
	s := newSession(t)
	ctx := context.Background()
	project, err := s.db.CreateProject(ctx, "Work")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := s.db.UpdateProjectSettings(ctx, project.ID, dir, "Run go test before finishing.", model.AccessFull, model.SessionSeparate); err != nil {
		t.Fatal(err)
	}

	projects := s.mustCall("list_projects", map[string]any{})["projects"].([]any)
	work := projects[1].(map[string]any)
	if work["source_path"] != dir || work["has_agent_rules"] != true || work["agent_rules"] != nil {
		t.Fatalf("list_projects Work = %v (rules should be flagged, not included)", work)
	}
	got := s.mustCall("get_project", map[string]any{"project": "work"})
	if got["agent_rules"] != "Run go test before finishing." {
		t.Fatalf("get_project = %v", got)
	}
	if byID := s.mustCall("get_project", map[string]any{"project": fmt.Sprint(project.ID)}); byID["name"] != "Work" {
		t.Fatalf("get_project by id = %v", byID)
	}
	if value, isError := s.call("get_project", map[string]any{"project": "Nope"}); !isError || !strings.Contains(value["error"].(string), "Inbox, Work") {
		t.Fatalf("missing project error = %v", value)
	}

	created := s.mustCall("create_task", map[string]any{
		"title": "Fix login", "project": "Work", "priority": "high", "due": "tomorrow",
		"notes": "Token refresh fails.\n- [ ] reproduce\n- [ ] fix", "tags": []string{"#backend"},
	})["task"].(map[string]any)
	id := created["id"].(float64)
	if created["notes"] != "Token refresh fails." || len(created["subtasks"].([]any)) != 2 || created["priority"] != "high" || created["due"] == nil {
		t.Fatalf("create_task = %v", created)
	}
	if _, isError := s.call("create_task", map[string]any{"title": "x", "priority": "urgent"}); !isError {
		t.Fatal("bad priority accepted")
	}
	if _, isError := s.call("create_task", map[string]any{"title": "x", "colour": "red"}); !isError {
		t.Fatal("unknown argument accepted")
	}

	// get_task brings the project's agent settings along.
	detail := s.mustCall("get_task", map[string]any{"id": id})
	if p := detail["project"].(map[string]any); p["source_path"] != dir || p["agent_rules"] == nil {
		t.Fatalf("get_task project = %v", p)
	}
	subtasks := detail["task"].(map[string]any)["subtasks"].([]any)
	firstSub := subtasks[0].(map[string]any)["id"]

	s.mustCall("set_task_status", map[string]any{"id": id, "status": "in_progress"})
	s.mustCall("set_subtask_done", map[string]any{"task_id": id, "subtask_id": firstSub, "done": true})
	added := s.mustCall("add_subtask", map[string]any{"task_id": id, "title": "add regression test"})
	s.mustCall("append_task_note", map[string]any{"id": id, "text": "Fixed the refresh race in auth.go."})

	task, err := s.db.Task(ctx, int64(id))
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "in_progress" || !task.Subtasks[0].Done || len(task.Subtasks) != 3 || task.Subtasks[2].ID != int64(added["id"].(float64)) {
		t.Fatalf("task after updates = %+v", task)
	}
	if task.Notes != "Token refresh fails.\n\nFixed the refresh race in auth.go." {
		t.Fatalf("notes = %q", task.Notes)
	}
	if task.Subtasks[0].ID != int64(firstSub.(float64)) {
		t.Fatal("subtask IDs changed after updates")
	}

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"set_task_status", map[string]any{"id": 999, "status": "done"}},
		{"set_task_status", map[string]any{"id": id, "status": "blocked"}},
		{"set_subtask_done", map[string]any{"task_id": id, "subtask_id": 999, "done": true}},
		{"append_task_note", map[string]any{"id": 999, "text": "x"}},
		{"add_subtask", map[string]any{"task_id": 999, "title": "x"}},
		{"get_task", map[string]any{"id": 999}},
	} {
		if _, isError := s.call(tc.name, tc.args); !isError {
			t.Errorf("%s(%v) succeeded, want an error", tc.name, tc.args)
		}
	}
}

func TestListTasksFilters(t *testing.T) {
	s := newSession(t)
	if _, err := s.db.CreateProject(context.Background(), "Work"); err != nil {
		t.Fatal(err)
	}
	for _, args := range []map[string]any{
		{"title": "A", "project": "Work", "tags": []string{"ui"}},
		{"title": "B", "project": "Work"},
		{"title": "C"},
	} {
		s.mustCall("create_task", args)
	}
	s.mustCall("set_task_status", map[string]any{"id": 2, "status": "in_progress"})
	s.mustCall("set_task_status", map[string]any{"id": 3, "status": "done"})

	count := func(args map[string]any) int {
		t.Helper()
		value := s.mustCall("list_tasks", args)
		return len(value["tasks"].([]any))
	}
	cases := []struct {
		args map[string]any
		want int
	}{
		{map[string]any{}, 2},
		{map[string]any{"status": "all"}, 3},
		{map[string]any{"status": "done"}, 1},
		{map[string]any{"status": "in_progress"}, 1},
		{map[string]any{"status": "todo"}, 1},
		{map[string]any{"project": "work", "status": "all"}, 2},
		{map[string]any{"tag": "ui"}, 1},
		{map[string]any{"query": "B"}, 1},
		{map[string]any{"status": "all", "limit": 1}, 1},
	}
	for _, tc := range cases {
		if got := count(tc.args); got != tc.want {
			t.Errorf("list_tasks(%v) returned %d tasks, want %d", tc.args, got, tc.want)
		}
	}
	if total := s.mustCall("list_tasks", map[string]any{"status": "all", "limit": 1})["total"]; total != float64(3) {
		t.Errorf("total with limit = %v, want 3", total)
	}
	if _, isError := s.call("list_tasks", map[string]any{"status": "later"}); !isError {
		t.Error("unknown status accepted")
	}
}

func TestReadAttachment(t *testing.T) {
	s := newSession(t)
	ctx := context.Background()
	task := model.Task{ProjectName: "Inbox", Title: "spec", Status: model.StatusTodo}
	if err := s.db.CreateTask(ctx, &task, nil); err != nil {
		t.Fatal(err)
	}
	a, err := s.db.AddAttachmentData(ctx, task.ID, "spec.txt", strings.NewReader("build the thing"))
	if err != nil {
		t.Fatal(err)
	}
	got := s.mustCall("get_task", map[string]any{"id": task.ID})
	atts := got["task"].(map[string]any)["attachments"].([]any)
	if len(atts) != 1 || atts[0].(map[string]any)["path"] != a.Path {
		t.Fatalf("get_task attachments = %v", atts)
	}
	// The text comes back as a second content block, after the metadata.
	data, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 99, "method": "tools/call",
		"params": map[string]any{"name": "read_attachment", "arguments": map[string]any{"attachment_id": a.ID}},
	})
	resp := s.exchange(string(data))[0]
	content := resp["result"].(map[string]any)["content"].([]any)
	if len(content) != 2 || content[1].(map[string]any)["text"] != "build the thing" {
		t.Fatalf("read_attachment content = %v", content)
	}
	if _, isError := s.call("read_attachment", map[string]any{"attachment_id": 12345}); !isError {
		t.Fatal("missing attachment didn't fail")
	}
}
