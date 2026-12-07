package runtime

import (
	"hino/schema"
	"time"
)

type EventType string

const (
	EventRunStarted        EventType = "run.started"
	EventModelStarted      EventType = "model.started"
	EventTextDelta         EventType = "model.text_delta"
	EventModelFinished     EventType = "model.finished"
	EventToolBatchStarted  EventType = "tool.batch_started"
	EventToolBatchFinished EventType = "tool.batch_finished"
	EventRunFinished       EventType = "run.finished"
	EventRunFailed         EventType = "run.failed"
	EventModelFailed       EventType = "model.failed"
)

type ModelPhase string

const (
	PhaseReAct     ModelPhase = "react"
	PhasePlanning  ModelPhase = "planning"
	PhaseTask      ModelPhase = "task"
	PhaseSynthesis ModelPhase = "synthesis"
	PhaseVerify    ModelPhase = "verify"
	PhaseReplan    ModelPhase = "replan"
	PhaseSummary   ModelPhase = "summary"
)

type AgentEvent struct {
	RunID     string
	Sequence  int64
	Type      EventType
	Timestamp time.Time

	Phase     ModelPhase
	ModelCall int

	Delta        string
	FinishReason schema.FinishReason
	Usage        schema.TokenUsage

	ToolNames      []string
	ToolErrorCount int

	Status RunStatus
	Error  string

	TaskID string
}
