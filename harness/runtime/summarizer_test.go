package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"hino/harness/contextmgr"
	"hino/schema"
)

func summaryTestConfig() contextmgr.SummarizationConfig {
	return contextmgr.SummarizationConfig{Enabled: true, TriggerRatio: .35, KeepRecent: 1, MaxOutputTokens: 128}
}

func summaryLogCall(id string) schema.ToolCall {
	return schema.ToolCall{ID: id, Name: "read_log", Arguments: "{}"}
}

func TestAgentRollingSummary(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{
		{response: makeToolResponse(summaryLogCall("A"))},
		{response: makeToolResponse(summaryLogCall("B"))},
		{response: makeStopResponse("Read log A; continue checking B.")},
		{response: makeStopResponse("diagnosis done")},
	}}
	a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 4, MaxToolCalls: 2}, 2048)
	a.config.Summarization = summaryTestConfig()
	events, results := a.RunStream(context.Background(), "summary-run", "diagnose")
	var summaryStarted, summaryFinished int
	for event := range events {
		if event.Phase != PhaseSummary {
			continue
		}
		if event.Type == EventModelStarted {
			summaryStarted++
			if event.ModelCall != 3 {
				t.Fatal("wrong summary model call")
			}
		}
		if event.Type == EventModelFinished {
			summaryFinished++
		}
	}
	outcome := <-results
	if outcome.Err != nil {
		t.Fatal(outcome.Err)
	}
	r := outcome.Result
	if summaryStarted != 1 || summaryFinished != 1 {
		t.Fatal("missing summary events")
	}
	assertRunResult(t, r, RunSucceeded, 4, 2, 4)
	if r.Usage.InputTokens != 400 || r.Usage.OutputTokens != 80 {
		t.Fatalf("summary usage not counted: %+v", r.Usage)
	}
	if len(mock.requests) != 4 {
		t.Fatal("wrong call count")
	}
	summaryReq := mock.requests[2]
	if len(summaryReq.ToolInfo) != 0 || summaryReq.MaxOutputTokens != 128 {
		t.Fatal("summary request has wrong capabilities")
	}
	var input summaryInput
	if err := json.Unmarshal([]byte(summaryReq.History[1].Content), &input); err != nil {
		t.Fatal(err)
	}
	if input.Goal != "diagnose" || len(input.History) != 2 || input.History[1].ToolCallID != "A" {
		t.Fatalf("wrong summary source: %+v", input)
	}
	h := mock.requests[3].History
	if len(h) != 5 || h[1].Content != "diagnose" || !strings.HasPrefix(h[2].Content, contextmgr.SummaryPrefix) || h[4].ToolCallID != "B" {
		t.Fatalf("wrong compacted history: %+v", h)
	}
	if r.Steps[0].ToolResults[0].Content != artifactTestContent {
		t.Fatal("original evidence lost")
	}
}

func appendSummaryBatches(t *testing.T, s *RunState) {
	t.Helper()
	for _, id := range []string{"A", "B"} {
		m := makeToolResponse(summaryLogCall(id)).Message
		if err := s.AppendMessages(m, schema.ToolMessage(schema.ToolResult{CallID: id, Name: "read_log", Content: strings.Repeat("log ", 500)})); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSummaryFailurePreservesHistory(t *testing.T) {
	modelErr := errors.New("summary unavailable")
	for _, tt := range []struct {
		name   string
		step   modelStep
		budget int
		want   error
	}{
		{"failure", modelStep{err: modelErr}, 2, modelErr},
		{"no progress", modelStep{response: makeStopResponse(strings.Repeat("long summary ", 1000))}, 2, ErrSummaryNoProgress},
		{"budget", modelStep{response: makeStopResponse("short")}, 1, ErrBudgetExceeded},
		{"unexpected tool", modelStep{response: makeToolResponse(summaryLogCall("X"))}, 2, ErrUnexpectedToolCalls},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mock := &scriptedModel{steps: []modelStep{tt.step}}
			a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: tt.budget, MaxToolCalls: 2}, 2048)
			a.config.Summarization = summaryTestConfig()
			s, err := a.startRun("failure", "diagnose")
			if err != nil {
				t.Fatal(err)
			}
			appendSummaryBatches(t, s)
			if tt.name == "budget" {
				if err := s.Budget().ConsumeModelCall(); err != nil {
					t.Fatal(err)
				}
			}
			before := s.Snapshot().History
			req := a.newRequest(s.result.History, a.runToolInfos(s))
			err = a.maybeSummarize(context.Background(), s, req)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v want %v", err, tt.want)
			}
			if s.hasSummary || !reflect.DeepEqual(before, s.Snapshot().History) {
				t.Fatal("history changed on failure")
			}
			if s.Budget().ModelCalls() != 1 || s.Budget().ToolCalls() != 0 {
				t.Fatal("wrong budget consumption")
			}
		})
	}
}

func TestSummaryDAGIsolation(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeStopResponse("task A compacted")}, {response: makeStopResponse("task B compacted")}}}
	a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 4, MaxToolCalls: 2}, 2048)
	a.config.Summarization = summaryTestConfig()
	parent, err := a.startRun("parent", "original goal")
	if err != nil {
		t.Fatal(err)
	}
	first, err := newTaskRunState(parent, "A", []schema.Message{schema.UserMessage("A goal")})
	if err != nil {
		t.Fatal(err)
	}
	second, err := newTaskRunState(parent, "B", []schema.Message{schema.UserMessage("B goal")})
	if err != nil {
		t.Fatal(err)
	}
	appendSummaryBatches(t, first)
	appendSummaryBatches(t, second)
	for _, s := range []*RunState{first, second} {
		if err := a.maybeSummarize(context.Background(), s, a.newRequest(s.result.History, a.runToolInfos(s))); err != nil {
			t.Fatal(err)
		}
	}
	if parent.hasSummary || first.result.History[1].Content != contextmgr.SummaryPrefix+"task A compacted" || second.result.History[1].Content != contextmgr.SummaryPrefix+"task B compacted" {
		t.Fatal("summary state leaked")
	}
	if parent.Budget().ModelCalls() != 2 || first.result.Usage.InputTokens != 100 || second.result.Usage.InputTokens != 100 || parent.result.Usage.InputTokens != 0 {
		t.Fatal("incorrect shared budget or isolated usage")
	}
}

func TestSummaryPreservesArtifactReferencesAcrossRolls(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeStopResponse("first compacted")}, {response: makeStopResponse("second compacted")}}}
	a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 4, MaxToolCalls: 3}, 2048)
	a.config.Summarization = summaryTestConfig()
	a.config.Summarization.TriggerRatio = .1
	s, err := a.startRun("artifact-summary", "diagnose")
	if err != nil {
		t.Fatal(err)
	}
	raw := schema.ToolResult{CallID: "artifact-call", Name: "read_log", ArtifactID: "artifact-123", OriginalRunes: 3000, Content: "[TOOL RESULT OFFLOADED]\nArtifact ID: artifact-123\nPreview:\n" + strings.Repeat("log ", 300)}
	message := makeToolResponse(summaryLogCall(raw.CallID)).Message
	if err := s.AppendMessages(message, schema.ToolMessage(raw)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordStep(StepRecord{Message: message, ToolResults: []schema.ToolResult{raw}}); err != nil {
		t.Fatal(err)
	}
	// Recent batch B stays unmodified during the first summary.
	appendBatch := func(id string) {
		t.Helper()
		if err := s.AppendMessages(makeToolResponse(summaryLogCall(id)).Message, schema.ToolMessage(schema.ToolResult{CallID: id, Name: "read_log", Content: strings.Repeat("log ", 500)})); err != nil {
			t.Fatal(err)
		}
	}
	appendBatch("B")
	for i := 0; i < 2; i++ {
		if i == 1 {
			appendBatch("C")
		}
		if err := a.maybeSummarize(context.Background(), s, a.newRequest(s.result.History, a.runToolInfos(s))); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(s.result.History[2].Content, "Artifact ID: artifact-123") {
			t.Fatal("artifact reference forgotten")
		}
	}
	if s.result.Steps[0].ToolResults[0] != raw {
		t.Fatal("raw step changed")
	}
}

func TestSummaryChoosesFittingPrefix(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeStopResponse("A compacted")}}}
	a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 4, MaxToolCalls: 3}, 1024)
	a.config.Summarization = summaryTestConfig()
	s, err := a.startRun("fit-prefix", "diagnose")
	if err != nil {
		t.Fatal(err)
	}
	// 两个旧批次一起放不下，但第一个可压缩。
	for _, id := range []string{"A", "B", "C"} {
		if err := s.AppendMessages(makeToolResponse(summaryLogCall(id)).Message, schema.ToolMessage(schema.ToolResult{CallID: id, Name: "read_log", Content: strings.Repeat("A", 1800)})); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.maybeSummarize(context.Background(), s, a.newRequest(s.result.History, a.runToolInfos(s))); err != nil {
		t.Fatal(err)
	}
	if len(mock.requests) != 1 {
		t.Fatal("missing summary call")
	}
	var input summaryInput
	if err := json.Unmarshal([]byte(mock.requests[0].History[1].Content), &input); err != nil {
		t.Fatal(err)
	}
	if len(input.History) != 2 || input.History[1].ToolCallID != "A" {
		t.Fatal("not the largest fitting prefix")
	}
}
