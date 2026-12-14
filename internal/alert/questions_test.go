package alert

import (
	"context"
	"strings"
	"testing"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

type fakeQuestions struct{ list []store.QuestionAlert }

func (f *fakeQuestions) LatestQuestionID(context.Context) (int64, error) {
	var id int64
	for _, q := range f.list {
		id = max(id, q.ID)
	}
	return id, nil
}

func (f *fakeQuestions) QuestionsAfter(_ context.Context, after int64) ([]store.QuestionAlert, error) {
	var out []store.QuestionAlert
	for _, q := range f.list {
		if q.ID > after && q.Status == model.QuestionPending {
			out = append(out, q)
		}
	}
	return out, nil
}

func question(id int64, title, text string) store.QuestionAlert {
	return store.QuestionAlert{AgentQuestion: model.AgentQuestion{ID: id, Agent: "claude", Question: text, Status: model.QuestionPending}, TaskTitle: title}
}

func TestQuestionWatcher(t *testing.T) {
	ctx := context.Background()
	src := &fakeQuestions{list: []store.QuestionAlert{question(1, "Old", "asked before")}}
	var w QuestionWatcher
	if got := w.Check(ctx, src); len(got) != 0 {
		t.Fatalf("first check notified about %d old questions", len(got))
	}
	src.list = append(src.list, question(2, "Ship", "Which database?"))
	got := w.Check(ctx, src)
	if len(got) != 1 || got[0].ID != 2 {
		t.Fatalf("Check() = %+v, want the new question", got)
	}
	if got := w.Check(ctx, src); len(got) != 0 {
		t.Fatal("notified twice about the same question")
	}

	title, body := QuestionMessage(got)
	if title != "Claude Code needs your answer: Ship" || body != "Which database?" {
		t.Fatalf("message = %q / %q", title, body)
	}
	approval := question(3, "Deploy", "Allow Bash?")
	approval.Kind = model.QuestionApproval
	if title, _ := QuestionMessage([]store.QuestionAlert{approval}); !strings.Contains(title, "needs your approval") {
		t.Fatalf("approval title = %q", title)
	}
	title, body = QuestionMessage([]store.QuestionAlert{got[0], approval})
	if title != "TickBox: 2 agents need you" || !strings.Contains(body, "Deploy: Allow Bash?") {
		t.Fatalf("message for two = %q / %q", title, body)
	}
}
