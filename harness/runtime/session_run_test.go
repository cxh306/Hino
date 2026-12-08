package runtime

import (
	"context"
	"errors"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

func TestRunInSession(t *testing.T) {
	ctx := context.Background()
	mock := &scriptedModel{steps: []modelStep{
		{response: makeToolResponse(makePortCall("call-1", 8080))},
		{response: makeStopResponse("8080 occupied")},
		{response: makeStopResponse("the service on 8080")},
		{err: errors.New("model unavailable")},
		{response: makeStopResponse("recovered")},
		{response: makeStopResponse("isolated")},
		{response: makeStopResponse("ordinary run")},
	}}
	agent := newTestAgent(t, mock, newPortRegistry(t, successfulPortHandler), RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}, 8192)
	session := NewSession()
	first, err := agent.RunInSession(ctx, session, "run-1", "check 8080")
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, first, RunSucceeded, 2, 1, 2)
	second, err := agent.RunInSession(ctx, session, "run-2", "which service?")
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, second, RunSucceeded, 1, 0, 1)
	history := mock.requests[2].History
	if len(history) != 4 || history[0].Role != schema.RoleSystem || history[1].Content != "check 8080" || history[2].Content != "8080 occupied" || history[3].Content != "which service?" {
		t.Fatalf("unexpected request: %+v", history)
	}
	for _, message := range history {
		if message.Role == schema.RoleTool || len(message.ToolCalls) > 0 {
			t.Fatalf("previous tool batch leaked: %+v", message)
		}
	}
	if _, err := agent.RunInSession(ctx, session, "run-3", "failed question"); err == nil {
		t.Fatal("expected failure")
	}
	if got := session.History(); len(got) != 4 {
		t.Fatalf("failed turn committed: %+v", got)
	}
	if _, err := agent.RunInSession(ctx, session, "run-4", "retry"); err != nil {
		t.Fatal(err)
	}
	for _, msg := range mock.requests[4].History {
		if msg.Content == "failed question" {
			t.Fatal("failed prompt leaked")
		}
	}
	if _, err := agent.RunInSession(ctx, NewSession(), "run-5", "different user"); err != nil {
		t.Fatal(err)
	}
	if len(mock.requests[5].History) != 2 {
		t.Fatal("session leaked")
	}
	if _, err := agent.Run(ctx, "run-6", "ordinary"); err != nil {
		t.Fatal(err)
	}
	if len(mock.requests[6].History) != 2 {
		t.Fatal("session leaked into Run")
	}
}

func TestRunInSessionStream(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeStopResponse("answer")}}}
	agent := newTestAgent(t, mock, tool.NewRegistry(), RunBudget{MaxModelCalls: 1}, 8192)
	session := NewSession()
	events, results := agent.RunInSessionStream(context.Background(), session, "stream-1", "question")
	for range events {
	}
	outcome := <-results
	if outcome.Err != nil || outcome.Result.Status != RunSucceeded {
		t.Fatalf("outcome: %+v", outcome)
	}
	if history := session.History(); len(history) != 2 || history[1].Content != "answer" {
		t.Fatalf("not committed: %+v", history)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := agent.RunInSession(ctx, session, "cancel", "question"); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	if len(session.History()) != 2 {
		t.Fatal("canceled turn committed")
	}
}

func TestRunInSessionBudgetFailure(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{
		{response: makeToolResponse(makePortCall("call-1", 8080))},
		{response: makeStopResponse("fresh budget")},
	}}
	agent := newTestAgent(t, mock, newPortRegistry(t, successfulPortHandler), RunBudget{MaxModelCalls: 1, MaxToolCalls: 1}, 8192)
	session := NewSession()
	first, err := agent.RunInSession(context.Background(), session, "budget-failed", "check port")
	if !errors.Is(err, ErrBudgetExceeded) || first.Status != RunBudgetExceeded {
		t.Fatalf("result: %+v, err=%v", first, err)
	}
	if len(session.History()) != 0 {
		t.Fatal("failed run committed")
	}
	next, err := agent.RunInSession(context.Background(), session, "budget-fresh", "try again")
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, next, RunSucceeded, 1, 0, 1)
	if len(mock.requests[1].History) != 2 {
		t.Fatal("failed tool batch leaked into new run")
	}
}
