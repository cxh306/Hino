package runtime

import (
	"context"
	"hino/components/model"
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
	events := make(chan AgentEvent, eventBufferSize)
	results := make(chan StreamResult[RunResult], 1)

	emitter := newEventEmitter(runID, events)

	go func() {
		defer close(events)
		defer close(results)

		result, err := a.run(
			ctx,
			runID,
			goal,
			emitter,
		)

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
) (*schema.GenerateResponse, error) {
	chatModel, err := a.modelRouter.Resolve(phase)
	if err != nil {
		return nil, err
	}
	streamingModel, ok := chatModel.(model.StreamingChatModel)

	if state.emitter == nil || !ok {
		return chatModel.Generate(ctx, request)
	}

	// 只输出 ReAct 和子任务执行过程。
	// Planner、Synthesis、Verifier 等内部响应不实时输出。
	if phase != PhaseReAct && phase != PhaseTask {
		return chatModel.Generate(ctx, request)
	}

	modelCall := state.Budget().ModelCalls()

	return streamingModel.Stream(
		ctx,
		request,
		func(delta string) error {
			return state.emit(ctx, AgentEvent{
				Type:      EventTextDelta,
				Phase:     phase,
				ModelCall: modelCall,
				Delta:     delta,
			})
		},
	)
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
