package alert

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// QuestionSource lists questions agents ask; *store.Store is one.
type QuestionSource interface {
	LatestQuestionID(ctx context.Context) (int64, error)
	QuestionsAfter(ctx context.Context, afterID int64) ([]store.QuestionAlert, error)
}

// QuestionWatcher spots new questions agents ask the user. The first check
// only records where things stand, so opening tickbox doesn't notify about
// questions asked earlier (they show on the task instead).
type QuestionWatcher struct {
	mu    sync.Mutex
	last  int64
	known bool
}

// Check returns the questions asked since the previous check that are
// still waiting for an answer.
func (w *QuestionWatcher) Check(ctx context.Context, src QuestionSource) []store.QuestionAlert {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.known {
		id, err := src.LatestQuestionID(ctx)
		if err != nil {
			return nil
		}
		w.last, w.known = id, true
		return nil
	}
	list, err := src.QuestionsAfter(ctx, w.last)
	if err != nil {
		return nil
	}
	// Questions answered before this check are skipped, but still count as
	// seen.
	if id, err := src.LatestQuestionID(ctx); err == nil && id > w.last {
		w.last = id
	}
	for _, q := range list {
		w.last = max(w.last, q.ID)
	}
	return list
}

// QuestionMessage words a notification for agents waiting on the user.
func QuestionMessage(list []store.QuestionAlert) (title, body string) {
	if len(list) == 0 {
		return "", ""
	}
	if len(list) == 1 {
		q := list[0]
		who := "An agent"
		if q.Agent != "" {
			who = agent.Name(q.Agent)
		}
		verb := "needs your answer"
		if q.Kind == model.QuestionApproval {
			verb = "needs your approval"
		}
		return fmt.Sprintf("%s %s: %s", who, verb, q.TaskTitle), clip(q.Question, 200)
	}
	lines := make([]string, 0, maxListed+1)
	for i, q := range list {
		if i == maxListed {
			lines = append(lines, fmt.Sprintf("and %d more", len(list)-maxListed))
			break
		}
		lines = append(lines, q.TaskTitle+": "+clip(q.Question, 80))
	}
	return fmt.Sprintf("TickBox: %d agents need you", len(list)), strings.Join(lines, "\n")
}

func clip(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit-1]) + "…"
	}
	return s
}
