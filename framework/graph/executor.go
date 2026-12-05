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
