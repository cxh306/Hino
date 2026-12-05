package graph

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrInvalidCompiledGraph = errors.New("invalid compiled graph")
	ErrDependencyNotReady   = errors.New("dependency is not ready")
)

type GraphResult struct {
	Outputs        map[string]any
	ExecutionOrder []string
}

type Executor struct {
	graph *CompiledGraph
}

func NewExecutor(graph *CompiledGraph) (*Executor, error) {
	if graph == nil ||
		len(graph.nodes) == 0 ||
		len(graph.order) != len(graph.nodes) {
		return nil, ErrInvalidCompiledGraph
	}

	return &Executor{
		graph: graph,
	}, nil
}

func (e *Executor) Execute(
	ctx context.Context,
) (GraphResult, error) {
	result := GraphResult{
		Outputs: make(
			map[string]any,
			len(e.graph.nodes),
		),
		ExecutionOrder: make(
			[]string,
			0,
			len(e.graph.nodes),
		),
	}

	for _, id := range e.graph.order {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		node, exists := e.graph.GetNode(id)
		if !exists {
			return result, fmt.Errorf(
				"%w: %q",
				ErrNodeNotFound,
				id,
			)
		}

		input, err := buildNodeInput(
			e.graph.dependencies[id],
			result.Outputs,
		)
		if err != nil {
			return result, fmt.Errorf(
				"prepare node %q: %w",
				id,
				err,
			)
		}

		output, err := node.Component.Invoke(ctx, input)
		if err != nil {
			return result, fmt.Errorf(
				"execute node %q: %w",
				id,
				err,
			)
		}

		// 防止节点忽略 Context 取消并返回成功结果。
		if err := ctx.Err(); err != nil {
			return result, err
		}

		result.Outputs[id] = output

		result.ExecutionOrder = append(
			result.ExecutionOrder,
			id,
		)
	}

	return result, nil
}

// buildNodeInput 根据直接依赖构建节点输入。
// 每次调用创建独立的 Map，但内部输出值为浅拷贝。
func buildNodeInput(
	dependencies []string,
	outputs map[string]any,
) (NodeInput, error) {
	input := make(NodeInput, len(dependencies))

	for _, dependency := range dependencies {
		output, exists := outputs[dependency]

		if !exists {
			return nil, fmt.Errorf(
				"%w: %q",
				ErrDependencyNotReady,
				dependency,
			)
		}

		input[dependency] = output
	}

	return input, nil
}
