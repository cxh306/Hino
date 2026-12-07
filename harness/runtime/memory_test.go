package runtime

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"hino/components/tool"
	"hino/harness/contextmgr"
	"hino/harness/memory"
	"hino/schema"
)

func addTestMemory(t *testing.T, a *Agent) *memory.LocalStore {
	t.Helper()
	store, err := memory.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), memory.Note{Key: "server.json", Content: "verify live port with query_port"}); err != nil {
		t.Fatal(err)
	}
	a.memoryStore = store
	return store
}

func hasMemoryMessage(history []schema.Message) bool {
	for _, m := range history {
		if m.Role == schema.RoleUser && strings.HasPrefix(m.Content, contextmgr.MemoryPrefix) {
			return true
		}
	}
	return false
}

func TestMemoryReActAcrossRuns(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeStopResponse("first")}, {response: makeStopResponse("second")}, {response: makeStopResponse("third")}}}
	a := newTestAgent(t, mock, tool.NewRegistry(), RunBudget{MaxModelCalls: 1, MaxToolCalls: 0}, 8192)
	s := addTestMemory(t, a)
	ctx := context.Background()
	first, err := a.Run(ctx, "run-1", "Read SERVER.JSON")
	if err != nil {
		t.Fatal(err)
	}
	if !hasMemoryMessage(mock.requests[0].History) || hasMemoryMessage(first.History) {
		t.Fatal("memory must exist in request only")
	}
	if first.ModelCalls != 1 || first.ToolCalls != 0 {
		t.Fatal("memory unexpectedly consumed model/tool budget")
	}
	if err := s.Put(ctx, memory.Note{Key: "server.json", Content: "updated reference"}); err != nil {
		t.Fatal(err)
	}
	second, err := a.Run(ctx, "run-2", "Read server.json")
	if err != nil {
		t.Fatal(err)
	}
	if !hasMemoryMessage(mock.requests[1].History) || !strings.Contains(mock.requests[1].History[1].Content, "updated reference") || hasMemoryMessage(second.History) {
		t.Fatal("next run did not refresh memory")
	}
	if _, err := a.Run(ctx, "run-3", "Read unrelated log"); err != nil {
		t.Fatal(err)
	}
	if hasMemoryMessage(mock.requests[2].History) {
		t.Fatal("unrelated memory leaked")
	}
}

func TestMemoryBudgetAndPhase(t *testing.T) {
	mock := &scriptedModel{}
	a := newTestAgent(t, mock, tool.NewRegistry(), RunBudget{MaxModelCalls: 1, MaxToolCalls: 0}, 256)
	state, err := a.startRun("run-1", "Read server.json")
	if err != nil {
		t.Fatal(err)
	}
	req := a.newRequest(state.result.History, nil)
	original := req.Clone()
	state.memory = []memory.Note{{Key: "server.json", Content: strings.Repeat("中", memory.MaxNoteRunes)}}
	got, err := a.attachRunMemory(state, req, PhaseReAct)
	if err != nil || !reflect.DeepEqual(got, original) {
		t.Fatalf("oversized memory must be skipped: %v", err)
	}
	// 使用足够大的窗口，验证注入位置及非任务阶段排除规则。
	a = newTestAgent(t, mock, tool.NewRegistry(), RunBudget{MaxModelCalls: 1, MaxToolCalls: 0}, 8192)
	state.memory = []memory.Note{{Key: "server.json", Content: "old unverified data"}}
	for _, phase := range []ModelPhase{PhaseSummary, PhaseSynthesis, PhaseVerify} {
		got, err := a.attachRunMemory(state, req, phase)
		if err != nil || !reflect.DeepEqual(got, original) {
			t.Fatalf("memory leaked into %s: %v", phase, err)
		}
	}
	for _, phase := range []ModelPhase{PhaseReAct, PhasePlanning, PhaseTask, PhaseReplan} {
		got, err := a.attachRunMemory(state, req, phase)
		if err != nil || !hasMemoryMessage(got.History) {
			t.Fatalf("missing memory: %s %v", phase, err)
		}
		if strings.Contains(got.History[0].Content, "old unverified data") || got.History[len(got.History)-1].Content != "Read server.json" {
			t.Fatal("memory promoted to system or goal changed")
		}
		if !reflect.DeepEqual(req, original) {
			t.Fatal("request mutated")
		}
	}
}

func TestMemoryPlanned(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{
		{response: makeStopResponse(`{"steps":["Read config"]}`)},
		{response: makeStopResponse("config checked")},
		{response: makeStopResponse("done")},
		{response: makeStopResponse(`{"passed":true,"feedback":""}`)},
	}}
	a := newTestAgent(t, mock, tool.NewRegistry(), RunBudget{MaxModelCalls: 4, MaxToolCalls: 0}, 8192)
	addTestMemory(t, a)
	r, err := a.RunPlanned(context.Background(), "run-planned", "Read server.json")
	if err != nil {
		t.Fatal(err)
	}
	if r.ModelCalls != 4 || len(mock.requests) != 4 {
		t.Fatal("incorrect call count")
	}
	for i, want := range []bool{true, true, false, false} {
		if hasMemoryMessage(mock.requests[i].History) != want {
			t.Fatalf("unexpected memory in call %d", i)
		}
	}
}

func TestMemoryDAG(t *testing.T) {
	mock := newDAGIntegrationModel(t, newDAGIntegrationPlan())
	mock.taskHandler = func(_ context.Context, prompt dagTestPrompt, request schema.GenerateRequest) (*schema.GenerateResponse, error) {
		if !hasMemoryMessage(request.History) {
			t.Errorf("missing root memory in task %s", prompt.TaskID)
		}
		return dagStopResponse(prompt.TaskID + " done"), nil
	}
	a := newDAGIntegrationAgent(t, mock, nil, RunBudget{MaxModelCalls: 6, MaxToolCalls: 0})
	addTestMemory(t, a)
	r, err := a.RunDAG(context.Background(), "run-dag", "Read server.json")
	if err != nil {
		t.Fatal(err)
	}
	if r.ModelCalls != 6 || len(r.Tasks) != 3 || hasMemoryMessage(r.History) {
		t.Fatal("incorrect DAG memory lifecycle")
	}
}
