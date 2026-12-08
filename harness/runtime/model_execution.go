package runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"hino/components/model"
	"hino/framework/callback"
	"hino/framework/middleware"
	"hino/framework/runnable"
	"hino/schema"
)

var (
	ErrInvalidModelExecutionConfig = errors.New(
		"invalid model execution config",
	)

	ErrNilModelResponse = errors.New(
		"model returned nil response",
	)
)

type ModelExecutionConfig struct {
	Timeout        time.Duration
	Retry          middleware.RetryConfig
	FallbackModels map[ModelPhase]model.ChatModel
	ShouldFallback func(error) bool
	Callbacks      []callback.Callback
}

func (c ModelExecutionConfig) Validate() error {
	if c.Timeout < 0 {
		return fmt.Errorf(
			"%w: negative timeout",
			ErrInvalidModelExecutionConfig,
		)
	}

	if c.Retry.MaxAttempts < 0 || c.Retry.Backoff < 0 {
		return fmt.Errorf(
			"%w: invalid retry config",
			ErrInvalidModelExecutionConfig,
		)
	}

	for phase, chatModel := range c.FallbackModels {
		if !isValidModelPhase(phase) {
			return fmt.Errorf("%w: %q", ErrInvalidPhase, phase)
		}

		if chatModel == nil {
			return fmt.Errorf("%w: %q", ErrNilPhaseModel, phase)
		}
	}

	return nil
}

func (c ModelExecutionConfig) Clone() ModelExecutionConfig {
	c.FallbackModels = maps.Clone(c.FallbackModels)
	c.Callbacks = slices.Clone(c.Callbacks)

	return c
}

// modelExecutionStop 表示 Runtime 层不可恢复错误。
// 保留原始错误，使 errors.Is 仍然能够识别预算错误。
type modelExecutionStop struct {
	err error
}

func (e *modelExecutionStop) Error() string {
	return e.err.Error()
}

func (e *modelExecutionStop) Unwrap() error {
	return e.err
}

func canRecoverModelError(
	ctx context.Context,
	err error,
	predicate func(error) bool,
) bool {
	if err == nil || ctx.Err() != nil || predicate == nil {
		return false
	}

	var stop *modelExecutionStop

	if errors.As(err, &stop) {
		return false
	}

	if errors.Is(err, context.Canceled) {
		return false
	}

	if errors.Is(err, ErrNilModelResponse) {
		return false
	}

	return predicate(err)
}

// invokeModelOnce 负责一次经过预算准入的模型调用。
func (a *Agent) invokeModelOnce(
	ctx context.Context,
	state *RunState,
	chatModel model.ChatModel,
	request schema.GenerateRequest,
	phase ModelPhase,
	componentName string,
	stream bool,
	usage *schema.TokenUsage,
) (*schema.GenerateResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	modelCall, err := state.Budget().AcquireModelCall()
	if err != nil {
		return nil, &modelExecutionStop{err: err}
	}
	state.lastModelCall = modelCall

	if err := state.emit(ctx, AgentEvent{
		Type:      EventModelStarted,
		Phase:     phase,
		ModelCall: modelCall,
	}); err != nil {
		return nil, &modelExecutionStop{err: err}
	}

	var component runnable.Runnable[
		schema.GenerateRequest,
		*schema.GenerateResponse,
	] = runnable.RunnableFunc[
		schema.GenerateRequest,
		*schema.GenerateResponse,
	](
		func(
			callCtx context.Context,
			req schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			var (
				response *schema.GenerateResponse
				err      error
			)

			if stream {
				streamingModel := chatModel.(model.StreamingChatModel)

				response, err = streamingModel.Stream(
					callCtx,
					req,
					func(delta string) error {
						emitErr := state.emit(
							callCtx,
							AgentEvent{
								Type:      EventTextDelta,
								Phase:     phase,
								ModelCall: modelCall,
								Delta:     delta,
							},
						)

						if emitErr != nil {
							return &modelExecutionStop{
								err: emitErr,
							}
						}

						return nil
					},
				)
			} else {
				response, err = chatModel.Generate(callCtx, req)
			}

			if err == nil && response == nil {
				return nil, ErrNilModelResponse
			}

			return response, err
		},
	)

	config := a.config.ModelExecution

	// Timeout 只约束单次模型执行，不包含 Retry Backoff。
	if config.Timeout > 0 {
		component = middleware.Wrap(
			component,
			middleware.WithTimeout[
				schema.GenerateRequest,
				*schema.GenerateResponse,
			](config.Timeout),
		)
	}

	// Callback 位于 Timeout 外层，观测本次完整调用。
	if len(config.Callbacks) > 0 {
		component = middleware.Wrap(
			component,
			callback.WithCallback[
				schema.GenerateRequest,
				*schema.GenerateResponse,
			](
				componentName,
				config.Callbacks...,
			),
		)
	}

	started := time.Now()
	response, err := component.Invoke(ctx, request.Clone())
	attempt := ModelAttempt{ModelCall: modelCall, Phase: phase, TaskID: state.taskID, Component: componentName, Duration: time.Since(started), Failed: err != nil}
	if response != nil {
		attempt.Usage = response.Usage
	}
	state.result.ModelAttempts = append(state.result.ModelAttempts, attempt)

	event := AgentEvent{
		Type:      EventModelFinished,
		Phase:     phase,
		ModelCall: modelCall,
	}

	// 成功或失败响应中，只要返回了 Usage，就累计统计。
	if response != nil {
		event.Usage = response.Usage
		event.FinishReason = response.FinishReason

		usage.Add(response.Usage)
	}

	if err != nil {
		event.Type = EventModelFailed
		event.Error = err.Error()
	}

	// 使用外层 Context，而不是已经超时的单次调用 Context。
	if emitErr := state.emit(ctx, event); emitErr != nil {
		return response, &modelExecutionStop{
			err: errors.Join(err, emitErr),
		}
	}

	return response, err
}

func (a *Agent) buildModelRunnable(
	state *RunState,
	chatModel model.ChatModel,
	phase ModelPhase,
	componentName string,
	stream bool,
	usage *schema.TokenUsage,
) runnable.Runnable[
	schema.GenerateRequest,
	*schema.GenerateResponse,
] {
	return runnable.RunnableFunc[
		schema.GenerateRequest,
		*schema.GenerateResponse,
	](
		func(
			ctx context.Context,
			request schema.GenerateRequest,
		) (*schema.GenerateResponse, error) {
			return a.invokeModelOnce(
				ctx,
				state,
				chatModel,
				request,
				phase,
				componentName,
				stream,
				usage,
			)
		},
	)
}
