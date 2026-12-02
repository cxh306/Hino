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
	"hino/schema"
)

type AgentConfig struct {
	SystemPrompt    string
	MaxOutputTokens int
	Temperature     float64
	Budget          RunBudget
}

type Agent struct {
	model      model.ChatModel
	registry   *tool.Registry
	executor   *tool.Executor
	contextMgr *contextmgr.Manager
	config     AgentConfig

	schemaRegistry *structured.SchemaRegistry
}

func NewAgent(
	chatModel model.ChatModel,
	registry *tool.Registry,
	executorConfig tool.ExecutorConfig,
	contextMgr *contextmgr.Manager,
	config AgentConfig,
	schemaRegistry *structured.SchemaRegistry,
) (*Agent, error) {
	if chatModel == nil ||
		registry == nil ||
		contextMgr == nil {
		return nil, ErrInvalidAgentConfig
	}

	if config.MaxOutputTokens < 0 ||
		math.IsNaN(config.Temperature) ||
		config.Temperature < 0 ||
		config.Temperature > 2 {
		return nil, ErrInvalidAgentConfig
	}

	if err := config.Budget.Validate(); err != nil {
		return nil, err
	}

	executor, err := tool.NewExecutor(
		registry,
		executorConfig,
	)
	if err != nil {
		return nil, err
	}

	return &Agent{
		model:          chatModel,
		registry:       registry,
		executor:       executor,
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
	state, err := a.startRun(runID, prompt)
	if err != nil {
		return RunResult{}, err
	}

	answer, err := a.runUntilStop(
		ctx,
		state,
		a.registry.Infos(),
	)

	return finishRun(ctx, state, answer, err)
}

// startRun 初始化一次独立的 Run。
func (a *Agent) startRun(
	runID string,
	prompt string,
) (*RunState, error) {
	if strings.TrimSpace(prompt) == "" {
		return nil, ErrInvalidPrompt
	}

	history := make([]schema.Message, 0, 2)

	if strings.TrimSpace(a.config.SystemPrompt) != "" {
		history = append(
			history,
			schema.SystemMessage(a.config.SystemPrompt),
		)
	}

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
) (string, error) {
	for {
		request := a.newRequest(
			state.result.History,
			toolInfos,
		)

		message, done, err := a.executeStep(
			ctx,
			state,
			request,
			true,
		)
		if err != nil {
			return "", err
		}

		if done {
			if err := state.AppendMessages(message); err != nil {
				return "", err
			}

			return message.Content, nil
		}
	}
}

// executeStep 是 Planner、ReAct、Synthesis 的统一执行入口。
//
// allowTools = true：允许执行工具并继续 ReAct。
// allowTools = false：只允许模型返回最终文本。
func (a *Agent) executeStep(
	ctx context.Context,
	state *RunState,
	request schema.GenerateRequest,
	allowTools bool,
) (
	message schema.Message,
	done bool,
	err error,
) {
	if err := ctx.Err(); err != nil {
		return schema.Message{}, false, err
	}

	// 1. 上下文预算管理。
	prepared, _, err := a.contextMgr.Prepare(request)
	if err != nil {
		return schema.Message{}, false, err
	}

	// Prepare 可能耗时，在实际调用前确认取消状态。
	if err := ctx.Err(); err != nil {
		return schema.Message{}, false, err
	}

	// 2. 模型调用预算。
	if err := state.Budget().ConsumeModelCall(); err != nil {
		return schema.Message{}, false, err
	}

	startedAt := time.Now()

	// 3. 调用模型。
	response, err := a.model.Generate(ctx, prepared)
	if err != nil {
		return schema.Message{}, false, err
	}

	if response == nil {
		return schema.Message{}, false, ErrInvalidModelResponse
	}

	// 4. 统一记录模型响应与 Token Usage。
	step := StepRecord{
		Message:      response.Message,
		FinishReason: response.FinishReason,
		Usage:        response.Usage,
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

	// 5. 校验模型响应语义。
	if err := validateModelResponse(response); err != nil {
		return schema.Message{}, false, err
	}

	// 6. 文本输出。
	if response.FinishReason == schema.FinishStop {
		return response.Message, true, nil
	}

	// 7. Planner 和 Synthesis 不允许执行工具。
	if !allowTools {
		return schema.Message{}, false, ErrUnexpectedToolCalls
	}

	calls := response.Message.ToolCalls

	if err := state.Budget().ConsumeToolCalls(len(calls)); err != nil {
		return schema.Message{}, false, err
	}

	results, err := a.executor.Execute(ctx, calls)
	if err != nil {
		return schema.Message{}, false, err
	}

	step.ToolResults = results

	// Executor 已经保证 ToolResult 的数量、ID 和顺序，
	// 不在这里重复校验。
	messages := make([]schema.Message, 0, len(results)+1)

	messages = append(messages, response.Message)

	for _, result := range results {
		messages = append(
			messages,
			schema.ToolMessage(result),
		)
	}

	if err := state.AppendMessages(messages...); err != nil {
		return schema.Message{}, false, err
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
