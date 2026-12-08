package runtime

import (
	"testing"
	"time"

	"hino/schema"
)

func TestRunMetrics(t *testing.T) {
	r := RunResult{
		ModelCalls: 4, ToolCalls: 5, // budget counters are not observation counts
		ModelAttempts: []ModelAttempt{
			{ModelCall: 1, Phase: PhaseReAct, Component: "react.primary", Failed: true, Duration: time.Second},
			{ModelCall: 2, Phase: PhaseReAct, Component: "react.fallback", Duration: 2 * time.Second, Usage: schema.TokenUsage{InputTokens: 3}},
		},
		ToolBatches: []ToolBatchObservation{
			{ModelCall: 2, Requested: 2, Returned: 2, ToolErrors: 1, Duration: time.Second},
			{ModelCall: 3, Requested: 2, Failed: true, Duration: 3 * time.Second},
		},
	}
	want := RunMetrics{ObservedModelAttempts: 2, FailedModelAttempts: 1, FallbackAttempts: 1, ModelDuration: 3 * time.Second, ObservedToolBatches: 2, FailedToolBatches: 1, RequestedTools: 4, ReturnedTools: 2, ToolErrors: 1, ToolBatchDuration: 4 * time.Second}
	if got := r.Metrics(); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	clone := r.Clone()
	clone.ModelAttempts[0].Failed = false
	clone.ToolBatches[0].ToolErrors = 0
	if r.Metrics() != want {
		t.Fatal("clone aliased observations")
	}
	if (RunResult{ModelCalls: 4}).Metrics() != (RunMetrics{}) {
		t.Fatal("older checkpoint must not invent observations")
	}
}
