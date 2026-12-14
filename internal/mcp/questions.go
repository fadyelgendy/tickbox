package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// pollInterval is how often a waiting question checks for its answer.
var pollInterval = time.Second

// maxWait is how long a question waits for an answer before telling the
// agent to carry on without one.
var maxWait = 23 * time.Hour

// blockingTools wait for the user, so they are served alongside other
// requests instead of holding them up.
var blockingTools = map[string]bool{"ask_user": true, "approve_action": true}

func (s *Server) questionTools() []tool {
	return []tool{
		{
			Name: "ask_user",
			Description: "Ask the user a question and wait for the answer. Use it when you need a decision you can't reasonably make yourself: " +
				"to clarify the task, to choose between options, or to get approval before something risky or irreversible. " +
				"The user is told an agent needs them and answers in tickbox; this call returns their answer, which can take minutes or hours. " +
				"Give options when the answer is a choice. Don't ask about things you can decide on your own.",
			Schema: object([]string{"question"}, map[string]any{
				"task_id":  integer("Task ID the question is about. Defaults to the task this agent run is working on."),
				"question": str("The question, short and self-contained."),
				"detail":   str("Optional context to help the user answer: what you found, the trade-offs, what you'd recommend."),
				"options": map[string]any{
					"type": "array", "items": map[string]any{"type": "string"},
					"description": "Choices for the user to pick from, e.g. [\"Use SQLite\", \"Use Postgres\"]. Leave out for an open question.",
				},
				"allow_text": map[string]any{"type": "boolean", "description": "With options, also let the user answer in their own words (default true)."},
				"approval":   map[string]any{"type": "boolean", "description": "Ask the user to Allow or Deny the action described in question and detail, instead of giving options."},
			}),
			Run: s.askUser,
		},
		{
			Name: "approve_action",
			Description: "Permission prompt handler: asks the user to allow or deny a tool call and waits for the answer. " +
				"tickbox passes it to Claude Code with --permission-prompt-tool; agents should call ask_user instead.",
			Schema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tool_name":   str("The tool that wants to run."),
					"input":       map[string]any{"type": "object", "description": "The tool's input."},
					"tool_use_id": str("The tool call's ID."),
				},
				"required": []string{"tool_name"},
			},
			Run: s.approveAction,
		},
	}
}

// waitForAnswer stores q and waits until the user answers it. If ctx ends
// or nobody answers in time, the question is withdrawn.
func (s *Server) waitForAnswer(ctx context.Context, q model.AgentQuestion) (model.AgentQuestion, error) {
	if q.TaskID == 0 {
		q.TaskID = s.taskID
	}
	if q.TaskID == 0 {
		return q, errors.New("task_id is required")
	}
	if s.runID > 0 && q.TaskID == s.taskID {
		q.RunID = s.runID
	}
	stored, err := s.store.AskQuestion(ctx, q)
	if err != nil {
		return q, err
	}
	s.logRun(stored, "⏸ waiting for you: %s", oneLine(stored.Question))
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	deadline := time.After(maxWait)
	withdraw := func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.store.CancelQuestion(c, stored.ID)
	}
	for {
		select {
		case <-ctx.Done():
			withdraw()
			return stored, ctx.Err()
		case <-deadline:
			withdraw()
			stored.Status = model.QuestionCancelled
			s.logRun(stored, "tickbox: nobody answered in time")
			return stored, nil
		case <-ticker.C:
			current, err := s.store.Question(ctx, stored.ID)
			if err != nil {
				continue
			}
			if current.Status == model.QuestionPending {
				continue
			}
			if current.Status == model.QuestionAnswered {
				s.logRun(current, "▶ you answered: %s", oneLine(current.Answer))
			}
			return current, nil
		}
	}
}

// logRun adds a line to the log of the run the question belongs to, so
// the question and answer show up with the agent's output.
func (s *Server) logRun(q model.AgentQuestion, format string, args ...any) {
	if q.RunID == 0 {
		return
	}
	c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	run, err := s.store.AgentRun(c, q.RunID)
	if err != nil || run.LogPath == "" {
		return
	}
	f, err := os.OpenFile(run.LogPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintf(f, "\n"+format+"\n", args...)
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:199]) + "…"
	}
	return s
}

func (s *Server) askUser(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		TaskID    int64    `json:"task_id"`
		Question  string   `json:"question"`
		Detail    string   `json:"detail"`
		Options   []string `json:"options"`
		AllowText *bool    `json:"allow_text"`
		Approval  bool     `json:"approval"`
	}
	if err := decode(args, &in); err != nil {
		return nil, err
	}
	q := model.AgentQuestion{TaskID: in.TaskID, Kind: model.QuestionAsk, Question: in.Question, Detail: in.Detail, Options: in.Options, AllowText: true}
	if in.AllowText != nil {
		q.AllowText = *in.AllowText
	}
	if in.Approval {
		q.Kind = model.QuestionApproval
	}
	answered, err := s.waitForAnswer(ctx, q)
	if err != nil {
		return nil, err
	}
	if answered.Status != model.QuestionAnswered {
		return map[string]any{"answered": false, "message": "The user didn't answer. Carry on with your best judgment and mention the open question in your summary."}, nil
	}
	out := map[string]any{"answered": true, "answer": answered.Answer}
	if answered.Kind == model.QuestionApproval {
		out["approved"] = answered.Answer == model.AnswerAllow
		if answered.Answer != model.AnswerAllow {
			out["message"] = "The user denied this. Don't do it; find another way or stop and explain in your summary."
		}
	}
	return out, nil
}

// approveAction answers Claude Code's permission prompts. Its result must
// be JSON text: {"behavior":"allow","updatedInput":…} or
// {"behavior":"deny","message":…}.
func (s *Server) approveAction(ctx context.Context, args json.RawMessage) (any, error) {
	var in struct {
		ToolName  string          `json:"tool_name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return nil, fmt.Errorf("invalid arguments: %w", err)
	}
	if len(in.Input) == 0 || string(in.Input) == "null" {
		in.Input = json.RawMessage("{}")
	}
	q := model.AgentQuestion{
		Kind:     model.QuestionApproval,
		Question: "Allow " + in.ToolName + "?",
		Detail:   describeToolInput(in.ToolName, in.Input),
	}
	if s.taskID == 0 {
		return map[string]any{"behavior": "deny", "message": "tickbox can't ask the user: this server isn't tied to a task."}, nil
	}
	answered, err := s.waitForAnswer(ctx, q)
	if err != nil {
		return nil, err
	}
	if answered.Status == model.QuestionAnswered && answered.Answer == model.AnswerAllow {
		return map[string]any{"behavior": "allow", "updatedInput": in.Input}, nil
	}
	message := "The user denied this action. Don't retry it; find another way or explain in your summary."
	if answered.Status != model.QuestionAnswered {
		message = "Nobody answered the permission request. Don't retry it; find another way or explain in your summary."
	} else if a := answered.Answer; a != model.AnswerDeny && a != model.AnswerAllow {
		message = "The user denied this action and said: " + a
	}
	return map[string]any{"behavior": "deny", "message": message}, nil
}

// describeToolInput words a tool call for the user to approve: the
// command, the file, or the input as JSON.
func describeToolInput(name string, input json.RawMessage) string {
	var fields map[string]any
	if json.Unmarshal(input, &fields) == nil {
		for _, key := range []string{"command", "file_path", "path", "url", "pattern", "query"} {
			if v, ok := fields[key].(string); ok && v != "" {
				detail := v
				if d, ok := fields["description"].(string); ok && d != "" {
					detail = d + "\n\n" + v
				}
				return detail
			}
		}
	}
	pretty, err := json.MarshalIndent(json.RawMessage(input), "", "  ")
	if err != nil {
		return string(input)
	}
	text := string(pretty)
	if len(text) > 4000 {
		text = text[:4000] + "\n…"
	}
	return text
}
