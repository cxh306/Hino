package graph

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
)

var (
	ErrInvalidFailurePolicy = errors.New("invalid failure policy")
	ErrDependencyFailed     = errors.New("strong dependency failed")
	ErrNodePanic            = errors.New("node panicked")
	ErrConditionPanic       = errors.New("edge condition panicked")
)

type FailurePolicy uint8

const (
	FailureFailFast FailurePolicy = iota
	FailureContinue
)

func (p FailurePolicy) Validate() error {
	switch p {
	case FailureFailFast, FailureContinue:
		return nil
	default:
		return fmt.Errorf("%w: %d", ErrInvalidFailurePolicy, p)
	}
}

// isDependencyFailed 判断节点是否需要向下游传播失败。
func isDependencyFailed(state NodeState) bool {
	return state.Status == NodeFailed ||
		(state.Status == NodeSkipped &&
			errors.Is(state.Err, ErrDependencyFailed))
}

// collectNodeErrors 按拓扑顺序汇总节点错误。
func collectNodeErrors(
	graph *CompiledGraph,
	nodeErrors map[string]error,
) error {
	var result error

	for _, id := range graph.order {
		if err, exists := nodeErrors[id]; exists {
			result = errors.Join(result, err)
		}
	}

	return result
}

// evaluateCondition 保护条件函数，防止 Panic 导致进程退出。
func evaluateCondition(
	ctx context.Context,
	condition EdgeCondition,
	output any,
) (active bool, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			active = false

			err = fmt.Errorf(
				"%w: %v\n%s",
				ErrConditionPanic,
				recovered,
				debug.Stack(),
			)
		}
	}()

	return condition(ctx, output)
}
