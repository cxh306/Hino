package runtime

import (
	"context"
	"hino/components/model"
	"hino/framework/middleware"
	"hino/schema"
)

const eventBufferSize = 16

type StreamResult[T any] struct {
	Result T
	Err    error
}

// RunStream 执行流式 ReAct Agent。
func (a *Agent) RunStream(
	ctx context.Context,
	runID string,
	goal string,
) (
	<-chan AgentEvent,
	<-chan StreamResult[RunResult],
) {
	return streamReAct(ctx, runID, func(emitter *eventEmitter) (RunResult, error) {
		return a.run(ctx, runID, goal, emitter)
	})
}

func streamReAct(ctx context.Context, runID string, run func(*eventEmitter) (RunResult, error)) (<-chan AgentEvent, <-chan StreamResult[RunResult]) {
	events := make(chan AgentEvent, eventBufferSize)
	results := make(chan StreamResult[RunResult], 1)

	emitter := newEventEmitter(runID, events)

	go func() {
		defer close(events)
		defer close(results)

		result, err := run(emitter)

		results <- StreamResult[RunResult]{
			Result: result,
			Err:    err,
		}

		emitRunTerminal(ctx, emitter, result)
	}()

	return events, results
}

// RunPlannedStream 执行流式 Planning Agent。
func (a *Agent) RunPlannedStream(
	ctx context.Context,
	runID string,
	goal string,
) (
	<-chan AgentEvent,
	<-chan StreamResult[PlannedRunResult],
) {
	events := make(chan AgentEvent, eventBufferSize)
	results := make(chan StreamResult[PlannedRunResult], 1)

	emitter := newEventEmitter(runID, events)

	go func() {
		defer close(events)
		defer close(results)

		result, err := a.runPlanned(
			ctx,
			runID,
			goal,
			emitter,
		)

		results <- StreamResult[PlannedRunResult]{
			Result: result,
			Err:    err,
		}

		emitRunTerminal(
			ctx,
			emitter,
			result.RunResult,
		)
	}()

	return events, results
}

// generate 根据当前执行方式选择 Generate 或 Stream。
func (a *Agent) generate(
	ctx context.Context,
	state *RunState,
	request schema.GenerateRequest,
	phase ModelPhase,
) (*schema.GenerateResponse, schema.TokenUsage, error) {
	var usage schema.TokenUsage

	chatModel, err := a.modelRouter.Resolve(phase)
	if err != nil {
		return nil, usage, err
	}

	_, supportsStreaming := chatModel.(model.StreamingChatModel)

	stream := state.emitter != nil &&
		supportsStreaming &&
		(phase == PhaseReAct || phase == PhaseTask)

	primary := a.buildModelRunnable(
		state,
		chatModel,
		phase,
		string(phase)+".primary",
		stream,
		&usage,
	)

	// 真正的流式执行不允许透明重试和降级。
	if stream {
		response, err := primary.Invoke(ctx, request)

		return response, usage, err
	}

	config := a.config.ModelExecution

	// Retry 只包装主模型。
	if config.Retry.MaxAttempts > 1 &&
		config.Retry.ShouldRetry != nil {
		retryConfig := config.Retry

		retryConfig.ShouldRetry = func(err error) bool {
			return canRecoverModelError(
				ctx,
				err,
				config.Retry.ShouldRetry,
			)
		}

		primary = middleware.Wrap(
			primary,
			middleware.WithRetry[
				schema.GenerateRequest,
				*schema.GenerateResponse,
			](retryConfig),
		)
	}

	// Fallback 位于 Retry 外层，备用模型最多调用一次。
	if fallbackModel, ok := config.FallbackModels[phase]; ok &&
		config.ShouldFallback != nil {
		backup := a.buildModelRunnable(
			state,
			fallbackModel,
			phase,
			string(phase)+".fallback",
			false,
			&usage,
		)

		primary = middleware.Wrap(
			primary,
			middleware.WithFallback(
				backup,
				func(err error) bool {
					return canRecoverModelError(
						ctx,
						err,
						config.ShouldFallback,
					)
				},
			),
		)
	}

	response, err := primary.Invoke(ctx, request)

	return response, usage, err
}

// emitRunTerminal 根据最终 RunStatus 发送终止事件。
func emitRunTerminal(
	ctx context.Context,
	emitter *eventEmitter,
	result RunResult,
) {
	// RunState 初始化失败，没有进入正常生命周期。
	if !result.Status.IsTerminal() {
		return
	}

	eventType := EventRunFailed

	if result.Status == RunSucceeded {
		eventType = EventRunFinished
	}

	// 最终结果已经确定。
	// 终止事件发送失败不能改变 RunResult。
	_ = emitter.emit(ctx, AgentEvent{
		Type:   eventType,
		Status: result.Status,
		Error:  result.Error,
	})
}
