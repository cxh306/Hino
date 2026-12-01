package runtime

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"hino/components/model"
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
}

func NewAgent(
	chatModel model.ChatModel,
	registry *tool.Registry,
	executorConfig tool.ExecutorConfig,
	contextMgr *contextmgr.Manager,
	config AgentConfig,
) (*Agent, error) {
	if chatModel == nil {
		return nil, fmt.Errorf(
			"%w: chat model is required",
			ErrInvalidAgentConfig,
		)
	}

	if registry == nil {
		return nil, fmt.Errorf(
			"%w: tool registry is required",
			ErrInvalidAgentConfig,
		)
	}

	if contextMgr == nil {
		return nil, fmt.Errorf(
			"%w: context manager is required",
			ErrInvalidAgentConfig,
		)
	}

	if config.MaxOutputTokens < 0 {
		return nil, fmt.Errorf(
			"%w: MaxOutputTokens cannot be negative",
			ErrInvalidAgentConfig,
		)
	}

	if math.IsNaN(config.Temperature) ||
		math.IsInf(config.Temperature, 0) ||
		config.Temperature < 0 ||
		config.Temperature > 2 {
		return nil, fmt.Errorf(
			"%w: temperature must be between 0 and 2",
			ErrInvalidAgentConfig,
		)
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
		model:      chatModel,
		registry:   registry,
		executor:   executor,
		contextMgr: contextMgr,
		config:     config,
	}, nil
}

// Run 执行一次独立的 Agent 任务。
func (a *Agent) Run(
	ctx context.Context,
	runID string,
	prompt string,
) (RunResult, error) {
	if strings.TrimSpace(prompt) == "" {
		return RunResult{}, ErrInvalidPrompt
	}

	// 1. 初始化消息历史。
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

	// 2. 创建独立的 RunState。
	state, err := NewRunState(
		runID,
		history,
		a.config.Budget,
	)
	if err != nil {
		return RunResult{}, err
	}

	if err := state.Start(); err != nil {
		return state.Snapshot(), err
	}

	if err := ctx.Err(); err != nil {
		return finishRun(
			state,
			RunCanceled,
			"",
			err,
		)
	}

	// 3. 本次 Run 使用固定的工具定义集合。
	toolInfos := a.registry.Infos()

	// 4. 驱动 ReAct Loop。
	for {
		if err := ctx.Err(); err != nil {
			return finishRun(
				state,
				RunCanceled,
				"",
				err,
			)
		}

		answer, done, err := a.executeStep(
			ctx,
			state,
			toolInfos,
		)

		if err != nil {
			return finishRun(
				state,
				classifyRunStatus(ctx, err),
				"",
				err,
			)
		}

		if err := ctx.Err(); err != nil {
			return finishRun(
				state,
				RunCanceled,
				"",
				err,
			)
		}

		if done {
			return finishRun(
				state,
				RunSucceeded,
				answer,
				nil,
			)
		}
	}
}

// executeStep 执行一轮模型推理及其对应的工具调用。
func (a *Agent) executeStep(
	ctx context.Context,
	state *RunState,
	toolInfos []schema.ToolInfo,
) (
	answer string,
	done bool,
	err error,
) {
	if err := ctx.Err(); err != nil {
		return "", false, err
	}

	// 1. 构造模型请求。
	request := schema.GenerateRequest{
		History:         cloneMessages(state.result.History),
		ToolInfo:        toolInfos,
		MaxOutputTokens: a.config.MaxOutputTokens,
		Temperature:     a.config.Temperature,
	}

	// 2. 执行上下文预算管理。
	prepared, _, err := a.contextMgr.Prepare(request)
	if err != nil {
		return "", false, fmt.Errorf(
			"prepare model context: %w",
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return "", false, err
	}

	// 3. 模型调用预算准入。
	if err := state.Budget().ConsumeModelCall(); err != nil {
		return "", false, err
	}

	startedAt := time.Now()

	// 4. 调用模型。
	response, err := a.model.Generate(
		ctx,
		prepared,
	)
	if err != nil {
		return "", false, fmt.Errorf(
			"generate model response: %w",
			err,
		)
	}

	if response == nil {
		return "", false, ErrInvalidModelResponse
	}

	// 5. 创建本轮执行记录。
	step := StepRecord{
		Message:      response.Message.Clone(),
		FinishReason: response.FinishReason,
		Usage:        response.Usage,
		StartedAt:    startedAt,
	}

	// 不论后续成功、失败或预算耗尽，
	// 已经获得的模型响应都只记录一次。
	defer func() {
		step.FinishedAt = time.Now()

		if recordErr := state.RecordStep(step); recordErr != nil {
			err = errors.Join(
				err,
				fmt.Errorf("record step: %w", recordErr),
			)

			answer = ""
			done = false
		}
	}()

	if err := ctx.Err(); err != nil {
		return "", false, err
	}

	// 6. 校验模型响应协议。
	if err := validateModelResponse(response); err != nil {
		return "", false, err
	}

	// 7. 根据 FinishReason 执行对应逻辑。
	switch response.FinishReason {
	case schema.FinishStop:
		if err := state.AppendMessages(
			response.Message,
		); err != nil {
			return "", false, err
		}

		return response.Message.Content, true, nil

	case schema.FinishToolCalls:
		calls := response.Message.ToolCalls

		// 对整个工具批次进行预算准入。
		if err := state.Budget().ConsumeToolCalls(
			len(calls),
		); err != nil {
			return "", false, err
		}

		// 执行工具。
		results, err := a.executor.Execute(
			ctx,
			calls,
		)
		if err != nil {
			return "", false, fmt.Errorf(
				"execute tool batch: %w",
				err,
			)
		}

		// 保留执行记录。
		step.ToolResults = results

		// 校验工具调用和结果是否正确对应。
		if err := validateToolResults(
			calls,
			results,
		); err != nil {
			return "", false, err
		}

		// 构造完整的 Assistant + Tool 消息组。
		messages := make(
			[]schema.Message,
			0,
			len(results)+1,
		)

		messages = append(messages, response.Message)

		for _, result := range results {
			messages = append(
				messages,
				schema.ToolMessage(result),
			)
		}

		if err := state.AppendMessages(
			messages...,
		); err != nil {
			return "", false, err
		}

		// 工具执行结束，但 Agent 尚未完成。
		// 外层 Run 将继续调用模型。
		return "", false, nil

	default:
		// 正常情况下已被 validateModelResponse 拦截。
		return "", false, ErrInvalidModelResponse
	}
}

// classifyRunStatus 将执行错误映射为 Run 终态。
func classifyRunStatus(
	ctx context.Context,
	err error,
) RunStatus {
	if ctx.Err() != nil {
		return RunCanceled
	}

	if errors.Is(err, ErrBudgetExceeded) {
		return RunBudgetExceeded
	}

	return RunFailed
}

// finishRun 统一完成状态转换和结果返回。
func finishRun(
	state *RunState,
	status RunStatus,
	answer string,
	err error,
) (RunResult, error) {
	if finishErr := state.Finish(
		status,
		answer,
		err,
	); finishErr != nil {
		return state.Snapshot(), errors.Join(
			err,
			finishErr,
		)
	}

	return state.Snapshot(), err
}
