package runtime

import (
	"context"
	"io"

	"hino/components/model"
	"hino/harness/token"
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
func (a *Agent) generate(ctx context.Context, state *RunState, request token.BudgetInput, phase ModelPhase) (*schema.Message, error) {
	input := make([]*schema.Message, len(request.History))
	for i := range request.History {
		input[i] = &request.History[i]
	}
	tools := make([]*schema.ToolInfo, len(request.ToolInfo))
	for i := range request.ToolInfo {
		tools[i] = &request.ToolInfo[i]
	}
	opts := []model.Option{model.WithTemperature(float32(a.config.Temperature)), model.WithMaxTokens(request.MaxOutputTokens), model.WithTools(tools), model.WithResponseFormat(request.ResponseFormat)}
	if state.emitter == nil || (phase != PhaseReAct && phase != PhaseTask) {
		return a.model.Generate(ctx, input, opts...)
	}
	sr, err := a.model.Stream(ctx, input, opts...)
	if err != nil {
		return nil, err
	}
	if sr == nil {
		return nil, ErrInvalidModelResponse
	}
	defer sr.Close()
	var chunks []*schema.Message
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		msg, err := sr.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if msg == nil {
			return nil, ErrInvalidModelResponse
		}
		if msg.Content != "" {
			if err := state.emit(ctx, AgentEvent{Type: EventTextDelta, Phase: phase, ModelCall: state.Budget().ModelCalls(), Delta: msg.Content}); err != nil {
				return nil, err
			}
		}
		chunks = append(chunks, msg)
	}
	return schema.ConcatMessages(chunks)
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
