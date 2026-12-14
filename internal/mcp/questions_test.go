package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"testing"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// askAndAnswer calls a blocking tool over a pipe that stays open, answers
// the question it raises, and returns the tool's text output.
func askAndAnswer(t *testing.T, s *session, name string, args any, answer func(q model.AgentQuestion) string) string {
	t.Helper()
	old := pollInterval
	pollInterval = 5 * time.Millisecond
	t.Cleanup(func() { pollInterval = old })

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.server.Serve(ctx, inR, outW); _ = outW.Close() }()

	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	if _, err := inW.Write(append(data, '\n')); err != nil {
		t.Fatal(err)
	}
	// While it waits, other calls are still served.
	ping, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "ping"})
	_, _ = inW.Write(append(ping, '\n'))
	reader := bufio.NewReader(outR)
	line, err := reader.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var first map[string]any
	_ = json.Unmarshal(line, &first)
	if first["id"].(float64) != 2 {
		t.Fatalf("first response = %s, want the ping while the question waits", line)
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		list, _ := s.db.PendingQuestions(context.Background())
		if len(list) == 1 {
			if err := s.db.AnswerQuestion(context.Background(), list[0].ID, answer(list[0])); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no question was asked")
		}
		time.Sleep(5 * time.Millisecond)
	}
	line, err = reader.ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	_ = inW.Close()
	var resp struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(line, &resp); err != nil || len(resp.Result.Content) == 0 {
		t.Fatalf("response %s: %v", line, err)
	}
	return resp.Result.Content[0].Text
}

func TestAskUserWaitsForTheAnswer(t *testing.T) {
	s := newSession(t)
	task := model.Task{ProjectName: "Inbox", Title: "pick", Status: model.StatusTodo}
	if err := s.db.CreateTask(context.Background(), &task, nil); err != nil {
		t.Fatal(err)
	}
	s.server.ForRun(task.ID, 0)
	text := askAndAnswer(t, s, "ask_user", map[string]any{"question": "Which one?", "options": []string{"A", "B"}}, func(q model.AgentQuestion) string {
		if q.TaskID != task.ID || len(q.Options) != 2 || !q.AllowText {
			t.Errorf("question = %+v", q)
		}
		return "B"
	})
	var out map[string]any
	_ = json.Unmarshal([]byte(text), &out)
	if out["answered"] != true || out["answer"] != "B" {
		t.Fatalf("ask_user returned %s", text)
	}
}

func TestApproveActionAnswersPermissionPrompts(t *testing.T) {
	for _, tc := range []struct{ answer, behavior string }{{model.AnswerAllow, "allow"}, {model.AnswerDeny, "deny"}} {
		s := newSession(t)
		task := model.Task{ProjectName: "Inbox", Title: "risky", Status: model.StatusTodo}
		if err := s.db.CreateTask(context.Background(), &task, nil); err != nil {
			t.Fatal(err)
		}
		s.server.ForRun(task.ID, 0)
		args := map[string]any{"tool_name": "Bash", "input": map[string]any{"command": "rm -rf build"}, "tool_use_id": "t1"}
		text := askAndAnswer(t, s, "approve_action", args, func(q model.AgentQuestion) string {
			if q.Kind != model.QuestionApproval || q.Detail != "rm -rf build" {
				t.Errorf("approval = %+v", q)
			}
			return tc.answer
		})
		var out map[string]any
		_ = json.Unmarshal([]byte(text), &out)
		if out["behavior"] != tc.behavior {
			t.Fatalf("%s: approve_action returned %s", tc.answer, text)
		}
		if tc.behavior == "allow" {
			if input, _ := out["updatedInput"].(map[string]any); input["command"] != "rm -rf build" {
				t.Fatalf("updatedInput = %v", out["updatedInput"])
			}
		}
	}
}

func TestAskUserNeedsATask(t *testing.T) {
	s := newSession(t)
	out, isError := s.call("ask_user", map[string]any{"question": "?"})
	if !isError || out["error"] != "task_id is required" {
		t.Fatalf("ask_user without a task = %v, %v", out, isError)
	}
}
