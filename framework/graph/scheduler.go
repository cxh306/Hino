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

	// 每次运行创建独立的 Routing State。
	routing := newRoutingState(e.graph)

	ready := make([]string, 0, nodeCount)

	for id, degree := range routing.remaining {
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

	// 已经进入 Succeeded 或 Skipped 的节点数量。
	settled := 0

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

		// ============================
		// Dispatch
		// ============================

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

			dependencies, err := routing.activeDependencies(
				e.graph,
				id,
			)
			if err != nil {
				stop(err)
				break
			}

			// 非根节点且没有任何 Active 入边。
			if len(e.graph.dependencies[id]) > 0 &&
				len(dependencies) == 0 {

				if err := result.finishNode(
					id,
					NodeSkipped,
					nil,
				); err != nil {
					stop(err)
					break
				}

				settled++

				// Skipped 节点的所有出边均失活。
				newReady, err := routing.resolveOutgoing(
					childCtx,
					e.graph,
					id,
					NodeSkipped,
					nil,
				)
				if err != nil {
					stop(err)
					break
				}

				ready = append(
					ready,
					newReady...,
				)

				// 不启动 Goroutine，不占用并发额度。
				continue
			}

			// 仅传递 Active 入边对应的输出。
			input, err := buildNodeInput(
				dependencies,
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

		// ============================
		// 判断调度是否结束
		// ============================

		if running == 0 {
			if firstErr != nil {
				break
			}

			if err := ctx.Err(); err != nil {
				stop(err)
				break
			}

			// 不能再使用 len(result.Outputs)。
			// Skipped 节点不会产生 Output。
			if settled == nodeCount {
				break
			}

			stop(fmt.Errorf(
				"%w: settled=%d total=%d",
				ErrSchedulerStalled,
				settled,
				nodeCount,
			))

			break
		}

		// ============================
		// Drain
		// ============================

		if firstErr != nil {
			// 前面已经判断 running > 0，
			// 因此仍然存在尚未接收的节点结果。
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

		// ============================
		// Receive
		// ============================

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

			// 先提交节点成功结果。
			if err := result.commitNode(
				execution.id,
				execution.output,
			); err != nil {
				stop(err)
				continue
			}

			settled++

			// 再根据节点输出解析所有出边。
			newReady, err := routing.resolveOutgoing(
				childCtx,
				e.graph,
				execution.id,
				NodeSucceeded,
				execution.output,
			)
			if err != nil {
				stop(err)
				continue
			}

			ready = append(
				ready,
				newReady...,
			)
		}
	}

	wg.Wait()

	return result, firstErr
}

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
