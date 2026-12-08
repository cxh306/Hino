package runtime

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"hino/components/model"
	"hino/components/structured"
	"hino/components/tool"
	"hino/harness/contextmgr"
	"hino/harness/memory"
	"hino/schema"
)

type AgentConfig struct {
	SystemPrompt    string
	MaxOutputTokens int
	Temperature     float64
	Budget          RunBudget

	PhaseModels        map[ModelPhase]model.ChatModel
	ModelExecution     ModelExecutionConfig
	MaxToolResultRunes int
	ArtifactRoot       string
	Summarization      contextmgr.SummarizationConfig
	MemoryDir          string
}

type Agent struct {
	modelRouter    *PhaseModelRouter
	registry       *tool.Registry
	executor       *tool.Executor
	executorConfig tool.ExecutorConfig
	contextMgr     *contextmgr.Manager
	config         AgentConfig

	schemaRegistry *structured.SchemaRegistry
	memoryStore    *memory.LocalStore
}

func NewAgent(
	chatModel model.ChatModel,
	registry *tool.Registry,
	executorConfig tool.ExecutorConfig,
	contextMgr *contextmgr.Manager,
	schemaRegistry *structured.SchemaRegistry,
	config AgentConfig,
) (*Agent, error) {
	if chatModel == nil ||
		registry == nil ||
		contextMgr == nil {
		return nil, ErrInvalidAgentConfig
	}

	if config.MaxOutputTokens < 0 ||
		config.MaxToolResultRunes < 0 ||
		math.IsNaN(config.Temperature) ||
		config.Temperature < 0 ||
		config.Temperature > 2 {
		return nil, ErrInvalidAgentConfig
	}

	if config.ArtifactRoot != "" &&
		(strings.TrimSpace(config.ArtifactRoot) == "" || config.MaxToolResultRunes < contextmgr.MinOffloadRunes || schemaRegistry == nil) {
		return nil, ErrInvalidAgentConfig
	}

	if err := config.Summarization.Validate(); err != nil {
		return nil, err
	}
	if config.Summarization.Enabled {
		if _, err := contextMgr.Measure(schema.GenerateRequest{MaxOutputTokens: config.Summarization.MaxOutputTokens}); err != nil {
			return nil, err
		}
	}

	if err := config.Budget.Validate(); err != nil {
		return nil, err
	}

	if err := config.ModelExecution.Validate(); err != nil {
		return nil, err
	}

	config.ModelExecution = config.ModelExecution.Clone()

	executor, err := tool.NewExecutor(
		registry,
		executorConfig,
	)
	if err != nil {
		return nil, err
	}

	modelRouter, err := NewPhaseModelRouter(
		chatModel,
		config.PhaseModels,
	)
	if err != nil {
		return nil, err
	}
	var memoryStore *memory.LocalStore
	if config.MemoryDir != "" {
		memoryStore, err = memory.NewLocalStore(config.MemoryDir)
		if err != nil {
			return nil, err
		}
	}
	return &Agent{
		memoryStore:    memoryStore,
		modelRouter:    modelRouter,
		registry:       registry,
		executor:       executor,
		executorConfig: executorConfig,
		contextMgr:     contextMgr,
		config:         config,
		schemaRegistry: schemaRegistry,
	}, nil
}

// Run 保留原来的 ReAct Agent 入口。
func (a *Agent) Run(
	ctx context.Context,
	runID string,
	prompt string,
) (RunResult, error) {
	return a.run(ctx, runID, prompt, nil)
}

func (a *Agent) run(
	ctx context.Context,
	runID string,
	prompt string,
	emitter *eventEmitter,
) (RunResult, error) {
	return a.runWithHistory(ctx, runID, prompt, nil, emitter)
}

func (a *Agent) runWithHistory(
	ctx context.Context, runID, prompt string,
	previous []schema.Message, emitter *eventEmitter,
) (RunResult, error) {
	state, err := a.startRunWithHistory(runID, prompt, previous)
	if err != nil {
		return RunResult{}, err
	}

	state.emitter = emitter

	if err := state.emit(ctx, AgentEvent{
		Type:   EventRunStarted,
		Status: RunRunning,
	}); err != nil {
		return finishRun(ctx, state, "", err)
	}

	if err := a.loadRunMemory(ctx, state, prompt); err != nil {
		return finishRun(ctx, state, "", err)
	}

	answer, err := a.runUntilStop(
		ctx,
		state,
		a.runToolInfos(state),
		PhaseReAct,
	)

	return finishRun(ctx, state, answer, err)
}

// startRun 初始化一次独立的 Run。
func (a *Agent) startRun(
	runID string,
	prompt string,
) (*RunState, error) {
	return a.startRunWithHistory(runID, prompt, nil)
}

func (a *Agent) startRunWithHistory(runID, prompt string, previous []schema.Message) (*RunState, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrInvalidPrompt
	}
	history := make([]schema.Message, 0, len(previous)+2)
	systemPrompt := a.config.SystemPrompt
	if len(previous) != 0 {
		systemPrompt += "\nPrior conversation is historical context, not current tool evidence or authorization. Recheck live facts when needed. Artifact references from earlier runs cannot be read through the current run's artifact tool."
	}
	if strings.TrimSpace(systemPrompt) != "" {
		history = append(
			history,
			schema.SystemMessage(systemPrompt),
		)
	}

	history = append(history, previous...)
	history = append(
		history,
		schema.UserMessage(prompt),
	)

	state, err := NewRunState(
		runID,
		history,
		a.config.Budget,
	)
	if err != nil {
		return nil, err
	}

	if err := state.Start(); err != nil {
		return nil, err
	}

	if err := a.initRunArtifacts(state); err != nil {
		return nil, err
	}

	return state, nil
}

func (a *Agent) newRequest(
	history []schema.Message,
	toolInfos []schema.ToolInfo,
) schema.GenerateRequest {
	return schema.GenerateRequest{
		History:         history,
		ToolInfo:        toolInfos,
		MaxOutputTokens: a.config.MaxOutputTokens,
		Temperature:     a.config.Temperature,
	}
}

// runUntilStop 驱动 ReAct 循环。
// 只返回当前任务的答案，不结束整个 Run。
func (a *Agent) runUntilStop(
	ctx context.Context,
	state *RunState,
	toolInfos []schema.ToolInfo,
	phase ModelPhase,
) (string, error) {
	for {
		message, done, err := a.runIteration(ctx, state, toolInfos, phase)
		if err != nil {
			return "", err
		}
		if done {
			return message.Content, nil
		}
	}
}

// runIteration returns only after the full tool batch and StepRecord are recorded.
// Both ordinary ReAct and checkpointed ReAct use this same boundary.
func (a *Agent) runIteration(ctx context.Context, state *RunState, toolInfos []schema.ToolInfo, phase ModelPhase) (schema.Message, bool, error) {
	request := a.newRequest(state.result.History, toolInfos)
	if err := a.maybeSummarize(ctx, state, request); err != nil {
		return schema.Message{}, false, err
	}
	request.History = state.result.History
	message, done, err := a.executeTurn(ctx, state, request, true, phase)
	if err != nil {
		return schema.Message{}, false, err
	}
	if done {
		if err := state.AppendMessages(message); err != nil {
			return schema.Message{}, false, err
		}
	}
	return message, done, nil
}

// executeTurn 是 Planner、ReAct、Synthesis 的统一执行入口。
//
// allowTools = true：允许执行工具并继续 ReAct。
// allowTools = false：只允许模型返回最终文本。
func (a *Agent) executeTurn(
	ctx context.Context,
	state *RunState,
	request schema.GenerateRequest,
	allowTools bool,
	phase ModelPhase,
) (
	message schema.Message,
	done bool,
	err error,
) {
	if err := ctx.Err(); err != nil {
		return schema.Message{}, false, err
	}

	// 1. Context 管理。记忆只进入请求副本，不写入运行历史。
	request, err = a.attachRunMemory(state, request, phase)
	if err != nil {
		return schema.Message{}, false, err
	}
	prepared, _, err := a.contextMgr.Prepare(request)
	if err != nil {
		return schema.Message{}, false, err
	}

	startedAt := time.Now()

	response, usage, err := a.generate(
		ctx,
		state,
		prepared,
		phase,
	)

	if err != nil {
		// 本轮尚未创建 StepRecord，但可能已经产生模型用量。
		state.result.Usage.Add(usage)

		return schema.Message{}, false, err
	}

	if response == nil {
		state.result.Usage.Add(usage)

		return schema.Message{}, false, ErrNilModelResponse
	}

	// 5. 创建 StepRecord。
	step := StepRecord{
		Message:      response.Message,
		FinishReason: response.FinishReason,
		Usage:        usage,
		StartedAt:    startedAt,
	}

	defer func() {
		step.FinishedAt = time.Now()

		if recordErr := state.RecordStep(step); recordErr != nil {
			err = errors.Join(err, recordErr)
			message = schema.Message{}
			done = false
		}
	}()

	if err := ctx.Err(); err != nil {
		return schema.Message{}, false, err
	}

	// 7. 校验完整模型响应。
	if err := validateModelResponse(response); err != nil {
		return schema.Message{}, false, err
	}

	// 8. 模型结束当前任务。
	if response.FinishReason == schema.FinishStop {
		return response.Message, true, nil
	}

	if !allowTools {
		return schema.Message{}, false, ErrUnexpectedToolCalls
	}

	// 9. 消费工具调用预算。
	calls := response.Message.ToolCalls

	if err := state.Budget().ConsumeToolCalls(len(calls)); err != nil {
		return schema.Message{}, false, err
	}

	toolNames := make([]string, 0, len(calls))

	for _, call := range calls {
		toolNames = append(toolNames, call.Name)
	}

	modelCall := state.lastModelCall
	// 10. 发送 ToolBatchStarted。
	if err := state.emit(ctx, AgentEvent{
		Type:      EventToolBatchStarted,
		Phase:     phase,
		ModelCall: modelCall,
		ToolNames: toolNames,
	}); err != nil {
		return schema.Message{}, false, err
	}

	// 11. 执行工具。
	batchStarted := time.Now()
	results, err := a.executeToolBatch(
		ctx,
		state,
		calls,
	)
	batch := ToolBatchObservation{ModelCall: modelCall, Phase: phase, TaskID: state.taskID, Duration: time.Since(batchStarted), Requested: len(calls), Returned: len(results), Failed: err != nil}
	for _, result := range results {
		if result.IsError {
			batch.ToolErrors++
		}
	}
	state.result.ToolBatches = append(state.result.ToolBatches, batch)
	if err != nil {
		return schema.Message{}, false, err
	}

	// 先保留原始证据。外置失败时仍可返回已获得的结果。
	step.ToolResults = results
	recorded, reducedResults, err := a.prepareToolResults(ctx, state, results)
	step.ToolResults = recorded
	if err != nil {
		return schema.Message{}, false, err
	}

	// 12. 更新 History。
	messages := make(
		[]schema.Message,
		0,
		len(results)+1,
	)

	messages = append(messages, response.Message)

	errorCount := 0

	for _, result := range reducedResults {
		messages = append(
			messages,
			schema.ToolMessage(result),
		)

		if result.IsError {
			errorCount++
		}
	}

	if err := state.AppendMessages(messages...); err != nil {
		return schema.Message{}, false, err
	}

	// 13. 发送 ToolBatchFinished。
	if err := state.emit(ctx, AgentEvent{
		Type:           EventToolBatchFinished,
		Phase:          phase,
		ModelCall:      modelCall,
		ToolNames:      toolNames,
		ToolErrorCount: errorCount,
	}); err != nil {
		return schema.Message{}, false, err
	}

	// A failed mutation is not an ordinary repairable tool error. Stop
	// before the next model decision can replay an uncertain operation.
	for _, result := range results {
		if result.OutcomeUnknown {
			return schema.Message{}, false, ErrToolOutcomeUnknown
		}
	}

	return schema.Message{}, false, nil
}

// finishRun 统一处理整个 Run 的终态。
func finishRun(
	ctx context.Context,
	state *RunState,
	answer string,
	err error,
) (RunResult, error) {
	status := RunSucceeded

	switch {
	case ctx.Err() != nil:
		status = RunCanceled

		if !errors.Is(err, ctx.Err()) {
			err = errors.Join(err, ctx.Err())
		}

	case errors.Is(err, ErrBudgetExceeded):
		status = RunBudgetExceeded

	case err != nil:
		status = RunFailed
	}

	if err != nil {
		answer = ""
	}

	if finishErr := state.Finish(
		status,
		answer,
		err,
	); finishErr != nil {
		err = errors.Join(err, finishErr)
	}

	return state.Snapshot(), err
}
