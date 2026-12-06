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

// Execute 默认采用 Fail-Fast，保持向后兼容。
func (e *Executor) Execute(
	ctx context.Context,
) (GraphResult, error) {
	return e.ExecuteWithPolicy(
		ctx,
		FailureFailFast,
	)
}

func (e *Executor) ExecuteWithPolicy(
	ctx context.Context,
	policy FailurePolicy,
) (result GraphResult, runErr error) {
	if err := policy.Validate(); err != nil {
		return GraphResult{}, err
	}

	result = newGraphResult(e.graph)

	routing := newRoutingState(e.graph)

	nodeErrors := make(map[string]error)

	defer func() {
		runErr = errors.Join(
			runErr,
			collectNodeErrors(e.graph, nodeErrors),
			result.finishUnfinished(),
		)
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

		decision, err := routing.inspectDependencies(
			e.graph,
			id,
		)
		if err != nil {
			return result, err
		}

		// 当前节点不满足执行条件。
		if !decision.ShouldExecute {
			skipErr := decision.skipError(id)

			if err := result.finishNode(
				id,
				NodeSkipped,
				skipErr,
			); err != nil {
				return result, err
			}

			_, err := routing.resolveOutgoing(
				ctx,
				e.graph,
				result.NodeStates[id],
				nil,
			)
			if err != nil {
				return result, err
			}

			continue
		}

		input, err := buildNodeInput(
			decision.ActiveDependencies,
			result.Outputs,
		)
		if err != nil {
			return result, fmt.Errorf(
				"prepare node %q: %w",
				id,
				err,
			)
		}

		if err := result.startNode(id); err != nil {
			return result, err
		}

		execution := executeScheduledNode(
			ctx,
			node,
			input,
		)

		// 父 Context 取消属于全局终止错误。
		if err := ctx.Err(); err != nil {
			stateErr := result.finishNode(
				id,
				NodeCanceled,
				err,
			)

			return result, errors.Join(err, stateErr)
		}

		// 节点执行失败。
		if execution.err != nil {
			nodeErr := fmt.Errorf(
				"execute node %q: %w",
				id,
				execution.err,
			)

			if err := result.finishNode(
				id,
				NodeFailed,
				execution.err,
			); err != nil {
				return result, errors.Join(nodeErr, err)
			}

			if policy == FailureFailFast {
				return result, nodeErr
			}

			nodeErrors[id] = nodeErr

			// Continue：继续传播当前节点的失败状态。
			_, err := routing.resolveOutgoing(
				ctx,
				e.graph,
				result.NodeStates[id],
				nil,
			)
			if err != nil {
				return result, err
			}

			continue
		}

		// 节点成功。
		if err := result.commitNode(
			id,
			execution.output,
		); err != nil {
			return result, err
		}

		_, err = routing.resolveOutgoing(
			ctx,
			e.graph,
			result.NodeStates[id],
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
