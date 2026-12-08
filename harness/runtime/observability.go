package runtime

import (
	"time"

	"hino/schema"
)

// ModelAttempt describes one invocation admitted by the model budget, after
// model.started was delivered. It excludes retry backoff and terminal event
// delivery, but includes streaming callbacks and the configured middleware.
// Failed describes invocation failure, not semantic or response-schema validity.
type ModelAttempt struct {
	ModelCall int
	Phase     ModelPhase
	TaskID    string
	Component string
	Duration  time.Duration
	Failed    bool
	Usage     schema.TokenUsage
}

// ToolBatchObservation measures a call to executeToolBatch, including ToolGate
// wait, approvals, worker scheduling and handler execution. It excludes
// reduction/offloading and does not claim to measure individual handler latency.
type ToolBatchObservation struct {
	ModelCall  int
	Phase      ModelPhase
	TaskID     string
	Duration   time.Duration
	Requested  int
	Returned   int
	ToolErrors int
	Failed     bool // batch-level error, distinct from individual ToolResult.IsError
}

// RunMetrics aggregates recorded observations only. Older checkpoint files may
// have no observations for the already-completed part of the run. Duration sums
// are work durations, not wall time (DAG tasks may overlap).
type RunMetrics struct {
	ObservedModelAttempts int
	FailedModelAttempts   int
	FallbackAttempts      int
	ModelDuration         time.Duration
	ObservedToolBatches   int
	FailedToolBatches     int
	RequestedTools        int
	ReturnedTools         int
	ToolErrors            int
	ToolBatchDuration     time.Duration
}

func (r RunResult) Metrics() RunMetrics {
	var m RunMetrics
	for _, attempt := range r.ModelAttempts {
		m.ObservedModelAttempts++
		if attempt.Failed {
			m.FailedModelAttempts++
		}
		if attempt.Component == string(attempt.Phase)+".fallback" {
			m.FallbackAttempts++
		}
		m.ModelDuration += attempt.Duration
	}
	for _, batch := range r.ToolBatches {
		m.ObservedToolBatches++
		if batch.Failed {
			m.FailedToolBatches++
		}
		m.RequestedTools += batch.Requested
		m.ReturnedTools += batch.Returned
		m.ToolErrors += batch.ToolErrors
		m.ToolBatchDuration += batch.Duration
	}
	return m
}
