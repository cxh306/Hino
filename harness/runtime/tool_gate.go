package runtime

import (
	"context"

	"hino/schema"
)

type toolGate chan struct{}

func newToolGate(
	toolInfos []schema.ToolInfo,
) toolGate {
	for _, info := range toolInfos {
		if !info.ParallelSafe {
			return make(toolGate, 1)
		}
	}

	return nil
}

func (g toolGate) acquire(
	ctx context.Context,
) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 所有工具均支持并发时，不进行额外串行化。
	if g == nil {
		return func() {}, nil
	}

	select {
	case g <- struct{}{}:
		// 避免在等待执行权限期间发生取消，
		// 但仍然继续执行工具。
		if err := ctx.Err(); err != nil {
			<-g
			return nil, err
		}

		return func() {
			<-g
		}, nil

	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *Agent) executeToolBatch(
	ctx context.Context,
	state *RunState,
	calls []schema.ToolCall,
) ([]schema.ToolResult, error) {
	release, err := state.toolGate.acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	executor := a.executor
	if state.artifacts != nil {
		executor = state.artifacts.executor
	}
	return executor.Execute(ctx, calls)
}
