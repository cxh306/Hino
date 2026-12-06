package graph

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrInvalidCompiledGraph = errors.New(
		"invalid compiled graph",
	)

	ErrDependencyNotReady = errors.New(
		"dependency is not ready",
	)
)

type GraphResult struct {
	Outputs        map[string]any
	ExecutionOrder []string
	NodeStates     map[string]NodeState
}

type Executor struct {
	graph *CompiledGraph
}

func NewExecutor(
	graph *CompiledGraph,
) (*Executor, error) {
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
) (result GraphResult, runErr error) {
	result = newGraphResult(e.graph)

	routing := newRoutingState(e.graph)

	defer func() {
		if err := result.finishUnfinished(); err != nil {
			runErr = errors.Join(runErr, err)
		}
	}()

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

		dependencies, err := routing.activeDependencies(
			e.graph,
			id,
		)
		if err != nil {
			return result, err
		}

		// 非根节点且所有入边均未激活。
		if len(e.graph.dependencies[id]) > 0 &&
			len(dependencies) == 0 {

			if err := result.finishNode(
				id,
				NodeSkipped,
				nil,
			); err != nil {
				return result, err
			}

			// 向下游传播 Skipped 状态。
			_, err := routing.resolveOutgoing(
				ctx,
				e.graph,
				id,
				NodeSkipped,
				nil,
			)
			if err != nil {
				return result, err
			}

			continue
		}

		// 仅使用 Active 入边对应的上游输出。
		input, err := buildNodeInput(
			dependencies,
			result.Outputs,
		)
		if err != nil {
			return result, fmt.Errorf(
				"prepare node %q: %w",
				id,
				err,
			)
		}

		// Pending -> Running
		if err := result.startNode(id); err != nil {
			return result, err
		}

		execution := executeScheduledNode(
			ctx,
			node,
			input,
		)

		// Graph Context 取消。
		if err := ctx.Err(); err != nil {
			stateErr := result.finishNode(
				id,
				NodeCanceled,
				err,
			)

			return result, errors.Join(err, stateErr)
		}

		// 节点自身执行失败。
		if execution.err != nil {
			stateErr := result.finishNode(
				id,
				NodeFailed,
				execution.err,
			)

			return result, errors.Join(
				fmt.Errorf(
					"execute node %q: %w",
					id,
					execution.err,
				),
				stateErr,
			)
		}

		// Running -> Succeeded
		if err := result.commitNode(
			id,
			execution.output,
		); err != nil {
			return result, err
		}

		// 节点成功提交后，根据输出解析所有出边。
		_, err = routing.resolveOutgoing(
			ctx,
			e.graph,
			id,
			NodeSucceeded,
			execution.output,
		)
		if err != nil {
			return result, err
		}
	}

	return result, nil
}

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
