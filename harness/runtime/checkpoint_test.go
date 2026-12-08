package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"

	"hino/schema"
)

func TestCheckpointPauseResume(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "run.json")
	f, err := OpenCheckpointFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var executed atomic.Int32
	registry := newPortRegistry(t, func(ctx context.Context, input testPortInput) (testPortOutput, error) {
		doc, err := f.load()
		if err != nil || doc.Phase != checkpointInFlight {
			t.Errorf("tool called before in-flight marker: %v %+v", err, doc)
		}
		executed.Add(1)
		return successfulPortHandler(ctx, input)
	})
	budget := RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}
	firstModel := &scriptedModel{steps: []modelStep{{response: makeToolResponse(makePortCall("call-1", 8080))}}}
	a := newTestAgent(t, firstModel, registry, budget, 8192)
	first, err := a.RunCheckpoint(ctx, f, "run-1", "check port", 1)
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, first, RunPaused, 1, 1, 1)
	if executed.Load() != 1 {
		t.Fatal("tool not executed exactly once before pause")
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	f, err = OpenCheckpointFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := a.RunCheckpoint(ctx, f, "other", "other goal", 0); !errors.Is(err, ErrCheckpointExists) {
		t.Fatalf("overwrote checkpoint: %v", err)
	}
	nextModel := &scriptedModel{steps: []modelStep{{response: makeStopResponse("port occupied")}}}
	a = newTestAgent(t, nextModel, registry, budget, 8192)
	done, err := a.ResumeCheckpoint(ctx, f, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertRunResult(t, done, RunSucceeded, 2, 1, 2)
	if m := done.Metrics(); m.ObservedModelAttempts != 2 || m.ObservedToolBatches != 1 || m.ReturnedTools != 1 {
		t.Fatalf("missing checkpoint observations: %+v", m)
	}

	if done.RunID != first.RunID || !done.StartedAt.Equal(first.StartedAt) || done.Answer != "port occupied" || done.Usage.TotalTokens() != 240 || executed.Load() != 1 {
		t.Fatalf("resumed: %+v, executed=%d", done, executed.Load())
	}
	h := nextModel.requests[0].History
	if len(h) != 4 || h[3].Role != schema.RoleTool || h[3].ToolCallID != "call-1" {
		t.Fatalf("missing tool history: %+v", h)
	}
	// Re-opening a completed checkpoint returns the answer without model/tool replay.
	cached, err := a.ResumeCheckpoint(ctx, f, 0)
	if err != nil || cached.Answer != done.Answer || len(nextModel.requests) != 1 || executed.Load() != 1 {
		t.Fatalf("completed replay: %v %+v", err, cached)
	}
}

func TestCheckpointRefusesUncertainReplay(t *testing.T) {
	ctx := context.Background()
	f, err := OpenCheckpointFile(filepath.Join(t.TempDir(), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	budget := RunBudget{MaxModelCalls: 2, MaxToolCalls: 1}
	mock := &scriptedModel{steps: []modelStep{{err: errors.New("interrupted")}}}
	a := newTestAgent(t, mock, newPortRegistry(t, successfulPortHandler), budget, 8192)
	if _, err := a.RunCheckpoint(ctx, f, "run", "goal", 0); err == nil {
		t.Fatal("expected interrupted run")
	}
	doc, err := f.load()
	if err != nil || doc.Phase != checkpointInFlight {
		t.Fatalf("phase=%s err=%v", doc.Phase, err)
	}
	if _, err := a.ResumeCheckpoint(ctx, f, 0); !errors.Is(err, ErrCheckpointUncertain) {
		t.Fatalf("unsafe resume: %v", err)
	}
	if len(mock.requests) != 1 {
		t.Fatal("model invoked on uncertain resume")
	}
}

func TestCheckpointBudgetNotReset(t *testing.T) {
	ctx := context.Background()
	f, err := OpenCheckpointFile(filepath.Join(t.TempDir(), "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	budget := RunBudget{MaxModelCalls: 1, MaxToolCalls: 1}
	registry := newPortRegistry(t, successfulPortHandler)
	firstModel := &scriptedModel{steps: []modelStep{{response: makeToolResponse(makePortCall("call-1", 8080))}}}
	a := newTestAgent(t, firstModel, registry, budget, 8192)
	if _, err := a.RunCheckpoint(ctx, f, "run", "goal", 1); err != nil {
		t.Fatal(err)
	}
	next := &scriptedModel{steps: []modelStep{{response: makeStopResponse("should not execute")}}}
	a = newTestAgent(t, next, registry, budget, 8192)
	result, err := a.ResumeCheckpoint(ctx, f, 0)
	if !errors.Is(err, ErrBudgetExceeded) || result.Status != RunBudgetExceeded || result.ModelCalls != 1 || len(next.requests) != 0 {
		t.Fatalf("budget reset: %+v %v", result, err)
	}
}
