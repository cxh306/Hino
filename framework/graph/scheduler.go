package graph

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
)

var (
	ErrInvalidConcurrency = errors.New(
		"max concurrent must be greater than zero",
	)

	ErrSchedulerStalled = errors.New(
		"graph scheduler stalled",
	)
)

type SchedulerConfig struct {
	MaxConcurrent int
}

type nodeExecutionResult struct {
	id     string
	output any
	err    error
}

func (e *Executor) ExecuteConcurrent(
	ctx context.Context,
	config SchedulerConfig,
) (result GraphResult, runErr error) {
	if config.MaxConcurrent <= 0 {
		return GraphResult{}, ErrInvalidConcurrency
	}

	nodeCount := len(e.graph.nodes)

	result = newGraphResult(e.graph)

	// 该清理操作在所有 Worker 退出后执行。
	defer func() {
		if err := result.finishUnfinished(); err != nil {
			runErr = errors.Join(runErr, err)
		}
	}()

	if err := ctx.Err(); err != nil {
		return result, err
	}

	maxConcurrent := min(
		config.MaxConcurrent,
		nodeCount,
	)

	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	remaining := e.graph.InDegrees()

	ready := make([]string, 0, nodeCount)

	for id, degree := range remaining {
		if degree == 0 {
			ready = append(ready, id)
		}
	}

	sort.Strings(ready)

	completed := make(
		chan nodeExecutionResult,
		maxConcurrent,
	)

	var wg sync.WaitGroup

	running := 0

	var firstErr error

	stop := func(err error) {
		if firstErr != nil {
			return
		}

		firstErr = err

		cancel()
	}

	for {
		if firstErr == nil {
			if err := ctx.Err(); err != nil {
				stop(err)
			}
		}

		// Dispatch
		for firstErr == nil &&
			len(ready) > 0 &&
			running < maxConcurrent {

			if err := ctx.Err(); err != nil {
				stop(err)
				break
			}

			id := ready[0]
			ready = ready[1:]

			node, exists := e.graph.GetNode(id)
			if !exists {
				stop(fmt.Errorf(
					"%w: %q",
					ErrNodeNotFound,
					id,
				))
				break
			}

			input, err := buildNodeInput(
				e.graph.dependencies[id],
				result.Outputs,
			)
			if err != nil {
				stop(fmt.Errorf(
					"prepare node %q: %w",
					id,
					err,
				))
				break
			}

			// Pending -> Running
			if err := result.startNode(id); err != nil {
				stop(err)
				break
			}

			running++

			wg.Add(1)

			go func(node Node, input NodeInput) {
				defer wg.Done()

				completed <- executeScheduledNode(
					childCtx,
					node,
					input,
				)
			}(node, input)
		}

		if running == 0 {
			if firstErr != nil {
				break
			}

			if err := ctx.Err(); err != nil {
				stop(err)
				break
			}

			if len(result.Outputs) == nodeCount {
				break
			}

			stop(fmt.Errorf(
				"%w: completed=%d total=%d",
				ErrSchedulerStalled,
				len(result.Outputs),
				nodeCount,
			))

			break
		}

		// Fail-Fast 后排空正在运行的节点。
		if firstErr != nil {
			execution := <-completed

			running--

			// Running -> Canceled
			if err := result.finishNode(
				execution.id,
				NodeCanceled,
				childCtx.Err(),
			); err != nil {
				firstErr = errors.Join(
					firstErr,
					err,
				)
			}

			continue
		}

		// Receive
		select {
		case <-ctx.Done():
			stop(ctx.Err())

		case execution := <-completed:
			running--

			// 父 Context 已经取消。
			if err := ctx.Err(); err != nil {
				stateErr := result.finishNode(
					execution.id,
					NodeCanceled,
					err,
				)

				stop(errors.Join(err, stateErr))

				continue
			}

			// 节点自身执行失败。
			if execution.err != nil {
				stateErr := result.finishNode(
					execution.id,
					NodeFailed,
					execution.err,
				)

				stop(errors.Join(
					fmt.Errorf(
						"execute node %q: %w",
						execution.id,
						execution.err,
					),
					stateErr,
				))

				continue
			}

			// Running -> Succeeded
			if err := result.commitNode(
				execution.id,
				execution.output,
			); err != nil {
				stop(err)
				continue
			}

			// 更新下游节点入度。
			for _, child := range e.graph.children[execution.id] {
				remaining[child]--

				if remaining[child] == 0 {
					ready = append(ready, child)
				}
			}
		}
	}

	// 回收所有已经启动的 Worker。
	wg.Wait()

	// defer 中将剩余 Pending 节点标记为 Skipped。
	return result, firstErr
}

// executeScheduledNode 为串行和并发执行提供统一的节点调用入口。
//
// Worker 只负责节点调用，不修改 NodeState、
// Outputs、ExecutionOrder 等调度状态。
func executeScheduledNode(
	ctx context.Context,
	node Node,
	input NodeInput,
) nodeExecutionResult {
	nodeCtx, cancel := withNodeContext(
		ctx,
		node.ID,
	)
	defer cancel()

	if err := nodeCtx.Err(); err != nil {
		return nodeExecutionResult{
			id:  node.ID,
			err: err,
		}
	}

	output, err := node.Component.Invoke(
		nodeCtx,
		input,
	)

	if err == nil {
		err = nodeCtx.Err()
	}

	return nodeExecutionResult{
		id:     node.ID,
		output: output,
		err:    err,
	}
}
