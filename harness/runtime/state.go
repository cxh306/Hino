package runtime

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"hino/harness/memory"
	"hino/schema"
)

type RunStatus string

const (
	RunCreated        RunStatus = "created"
	RunRunning        RunStatus = "running"
	RunPaused         RunStatus = "paused" // checkpointed invocation; logical Run is not terminal
	RunSucceeded      RunStatus = "succeeded"
	RunFailed         RunStatus = "failed"
	RunCanceled       RunStatus = "canceled"
	RunBudgetExceeded RunStatus = "budget_exceeded"
)

func (s RunStatus) IsTerminal() bool {
	switch s {
	case RunSucceeded,
		RunFailed,
		RunCanceled,
		RunBudgetExceeded:
		return true

	default:
		return false
	}
}

// StepRecord 记录一次模型响应及对应的工具执行结果。
type StepRecord struct {
	Index        int
	Message      schema.Message
	FinishReason schema.FinishReason
	ToolResults  []schema.ToolResult
	Usage        schema.TokenUsage

	StartedAt  time.Time
	FinishedAt time.Time

	TaskID string
}

func (s StepRecord) Clone() StepRecord {
	s.Message = s.Message.Clone()
	s.ToolResults = slices.Clone(s.ToolResults)

	return s
}

// RunResult 是一次 Agent Run 的执行报告。
type RunResult struct {
	RunID       string
	ArtifactDir string
	Status      RunStatus

	Answer string
	Error  string

	History []schema.Message
	Steps   []StepRecord

	ModelAttempts []ModelAttempt         `json:",omitempty"`
	ToolBatches   []ToolBatchObservation `json:",omitempty"`

	Usage schema.TokenUsage

	ModelCalls int
	ToolCalls  int

	StartedAt  time.Time
	FinishedAt time.Time
}

func (r RunResult) Clone() RunResult {
	r.History = cloneMessages(r.History)

	r.Steps = slices.Clone(r.Steps)
	r.ModelAttempts = slices.Clone(r.ModelAttempts)
	r.ToolBatches = slices.Clone(r.ToolBatches)

	for i := range r.Steps {
		r.Steps[i] = r.Steps[i].Clone()
	}

	return r
}

// RunState 由单个 Agent Loop Goroutine 独占管理。
type RunState struct {
	result  RunResult
	tracker *BudgetTracker
	emitter *eventEmitter

	taskID        string
	toolGate      toolGate
	lastModelCall int
	artifacts     *runArtifacts
	hasSummary    bool
	memory        []memory.Note // 根 Run 检索后只读，DAG 子任务共享
}

func newTaskRunState(
	parent *RunState,
	taskID string,
	history []schema.Message,
) (*RunState, error) {
	state, err := NewRunState(
		parent.result.RunID,
		history,
		parent.tracker.budget,
	)
	if err != nil {
		return nil, err
	}

	// 子任务使用独立的 History、Steps 和 Usage，
	// 但共享父任务的预算及事件发送器。
	state.tracker = parent.tracker
	state.emitter = parent.emitter
	state.toolGate = parent.toolGate
	state.artifacts = parent.artifacts
	state.memory = parent.memory
	state.result.ArtifactDir = parent.result.ArtifactDir
	state.taskID = taskID

	if err := state.Start(); err != nil {
		return nil, err
	}

	return state, nil
}

func (s *RunState) emit(
	ctx context.Context,
	event AgentEvent,
) error {
	if s.emitter == nil {
		return nil
	}

	event.TaskID = s.taskID

	return s.emitter.emit(ctx, event)
}

func NewRunState(
	runID string,
	history []schema.Message,
	budget RunBudget,
) (*RunState, error) {
	if strings.TrimSpace(runID) == "" {
		return nil, ErrInvalidRunID
	}

	tracker, err := NewBudgetTracker(budget)
	if err != nil {
		return nil, err
	}

	return &RunState{
		result: RunResult{
			RunID:   runID,
			Status:  RunCreated,
			History: cloneMessages(history),
		},
		tracker: tracker,
	}, nil
}

// Start 将 Run 从 Created 转换为 Running。
func (s *RunState) Start() error {
	if s.result.Status != RunCreated {
		return fmt.Errorf(
			"%w: %s -> %s",
			ErrInvalidTransition,
			s.result.Status,
			RunRunning,
		)
	}

	s.result.Status = RunRunning
	s.result.StartedAt = time.Now()

	return nil
}

func (s *RunState) Status() RunStatus {
	return s.result.Status
}

// Budget 返回当前 Run 的预算管理器。
// 仅允许 Run 的所有者在 Running 状态下消耗预算。
func (s *RunState) Budget() *BudgetTracker {
	return s.tracker
}

// AppendMessages 追加完整消息历史。
func (s *RunState) AppendMessages(
	messages ...schema.Message,
) error {
	if err := s.requireRunning(); err != nil {
		return err
	}

	for _, message := range messages {
		s.result.History = append(
			s.result.History,
			message.Clone(),
		)
	}

	return nil
}

// RecordStep 记录一个执行步骤并累计模型 Usage。
// Step 编号由 RunState 统一生成，从 1 开始。
func (s *RunState) RecordStep(step StepRecord) error {
	if err := s.requireRunning(); err != nil {
		return err
	}

	step = step.Clone()
	step.TaskID = s.taskID
	step.Index = len(s.result.Steps) + 1

	s.result.Steps = append(
		s.result.Steps,
		step,
	)

	addUsage(&s.result.Usage, step.Usage)

	return nil
}

// Finish 将当前 Run 转换为终态。
func (s *RunState) Finish(
	status RunStatus,
	answer string,
	err error,
) error {
	if err := s.requireRunning(); err != nil {
		return err
	}

	if !status.IsTerminal() {
		return fmt.Errorf(
			"%w: %s -> %s",
			ErrInvalidTransition,
			s.result.Status,
			status,
		)
	}

	if status == RunSucceeded && err != nil {
		return fmt.Errorf(
			"%w: succeeded run cannot contain an error",
			ErrInvalidRunResult,
		)
	}

	if status != RunSucceeded && err == nil {
		return fmt.Errorf(
			"%w: unsuccessful run requires an error",
			ErrInvalidRunResult,
		)
	}

	s.result.Status = status
	s.result.Answer = answer
	s.result.FinishedAt = time.Now()

	if err != nil {
		s.result.Error = err.Error()
	}

	return nil
}

// Snapshot 返回独立的 RunResult 快照。
func (s *RunState) Snapshot() RunResult {
	result := s.result.Clone()

	result.ModelCalls, result.ToolCalls = s.tracker.Counts()

	return result
}

func (s *RunState) requireRunning() error {
	if s.result.Status != RunRunning {
		return fmt.Errorf(
			"%w: run is %s, expected running",
			ErrInvalidTransition,
			s.result.Status,
		)
	}

	return nil
}

func cloneMessages(
	messages []schema.Message,
) []schema.Message {
	result := slices.Clone(messages)

	for i := range result {
		result[i] = result[i].Clone()
	}

	return result
}

// 累计 Usage，不重复计算 Cache 和 Reasoning Token。
func addUsage(
	dst *schema.TokenUsage,
	src schema.TokenUsage,
) {
	dst.InputTokens += src.InputTokens
	dst.OutputTokens += src.OutputTokens
	dst.CacheReadTokens += src.CacheReadTokens
	dst.CacheWriteTokens += src.CacheWriteTokens
	dst.ReasoningTokens += src.ReasoningTokens
}
