package store

import (
	"context"
	"errors"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
)

func TestQuestionLifecycle(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	task := newTimerTask(t, s, "Pick a database")
	if _, err := s.DB.ExecContext(ctx, `UPDATE projects SET source_path=? WHERE id=?`, t.TempDir(), task.ProjectID); err != nil {
		t.Fatal(err)
	}
	run, err := s.StartAgentRun(ctx, task.ID, "claude", func(int64) string { return t.TempDir() + "/run.log" })
	if err != nil {
		t.Fatal(err)
	}
	before, _ := s.LatestQuestionID(ctx)

	q, err := s.AskQuestion(ctx, model.AgentQuestion{TaskID: task.ID, Question: " Which database? ", Options: []string{"SQLite", " ", "Postgres"}})
	if err != nil {
		t.Fatal(err)
	}
	if q.RunID != run.ID || q.Agent != "claude" || q.Status != model.QuestionPending || q.Question != "Which database?" {
		t.Fatalf("AskQuestion() = %+v", q)
	}
	if len(q.Options) != 2 || q.Options[1] != "Postgres" {
		t.Fatalf("options = %q, want blanks dropped", q.Options)
	}
	loaded, err := s.Task(ctx, task.ID)
	if err != nil || loaded.Question == nil || loaded.Question.ID != q.ID {
		t.Fatalf("Task().Question = %+v, %v", loaded.Question, err)
	}
	alerts, _ := s.QuestionsAfter(ctx, before)
	if len(alerts) != 1 || alerts[0].TaskTitle != "Pick a database" {
		t.Fatalf("QuestionsAfter() = %+v", alerts)
	}

	if err := s.AnswerQuestion(ctx, q.ID, "SQLite"); err != nil {
		t.Fatal(err)
	}
	if err := s.AnswerQuestion(ctx, q.ID, "Postgres"); !errors.Is(err, ErrQuestionClosed) {
		t.Fatalf("second answer error = %v, want ErrQuestionClosed", err)
	}
	got, _ := s.Question(ctx, q.ID)
	if got.Answer != "SQLite" || got.Status != model.QuestionAnswered || got.AnsweredAt == nil {
		t.Fatalf("answered question = %+v", got)
	}
	if p, _ := s.PendingQuestion(ctx, task.ID); p != nil {
		t.Fatalf("PendingQuestion() after answer = %+v", p)
	}

	// An approval has Allow and Deny, and no free text.
	approval, err := s.AskQuestion(ctx, model.AgentQuestion{TaskID: task.ID, Kind: model.QuestionApproval, Question: "Allow Bash?", AllowText: true, Options: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	if approval.AllowText || len(approval.Options) != 0 || len(approval.Choices()) != 2 {
		t.Fatalf("approval = %+v", approval)
	}
	// Questions left open when the run ends are withdrawn.
	if err := s.FinishAgentRun(ctx, run.ID, model.AgentCancelled, "", "", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Question(ctx, approval.ID); got.Status != model.QuestionCancelled {
		t.Fatalf("question after the run ended = %s, want cancelled", got.Status)
	}
	if err := s.AnswerQuestion(ctx, approval.ID, model.AnswerAllow); !errors.Is(err, ErrQuestionClosed) {
		t.Fatalf("answering a withdrawn question: %v", err)
	}
	if _, err := s.AskQuestion(ctx, model.AgentQuestion{TaskID: 9999, Question: "?"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("question on a missing task: %v", err)
	}
}
