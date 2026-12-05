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
) (GraphResult, error) {
	if config.MaxConcurrent <= 0 {
		return GraphResult{}, ErrInvalidConcurrency
	}

	nodeCount := len(e.graph.nodes)

	result := GraphResult{
		Outputs: make(
			map[string]any,
			nodeCount,
		),
		ExecutionOrder: make(
			[]string,
			0,
			nodeCount,
		),
	}

	if err := ctx.Err(); err != nil {
		return result, err
	}

	maxConcurrent := min(
		config.MaxConcurrent,
		nodeCount,
	)

	childCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// 每次执行独立维护入度表。
	remaining := e.graph.InDegrees()

	// 初始化 Ready Queue。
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

	// 记录首次错误并停止后续调度。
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

		// Dispatch：启动已经满足依赖条件的节点。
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

			// 必须在 Scheduler 中构建输入。
			// Worker 不直接访问全局 Outputs Map。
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

		// 没有正在运行的节点。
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

			// 合法 DAG 正常执行时不应该进入这里。
			stop(fmt.Errorf(
				"%w: completed=%d total=%d",
				ErrSchedulerStalled,
				len(result.Outputs),
				nodeCount,
			))

			break
		}

		// 已经进入停止状态。
		// 排空所有已启动节点的结果，不再提交输出。
		if firstErr != nil {
			<-completed

			running--

			continue
		}

		// Receive：等待节点完成或者父 Context 取消。
		select {
		case <-ctx.Done():
			stop(ctx.Err())

		case execution := <-completed:
			running--

			if err := ctx.Err(); err != nil {
				stop(err)
				continue
			}

			if execution.err != nil {
				stop(fmt.Errorf(
					"execute node %q: %w",
					execution.id,
					execution.err,
				))

				continue
			}

			// 只有 Scheduler 可以修改全局执行结果。
			result.Outputs[execution.id] = execution.output

			result.ExecutionOrder = append(
				result.ExecutionOrder,
				execution.id,
			)

			// 当前节点成功完成，更新下游节点入度。
			for _, child := range e.graph.children[execution.id] {
				remaining[child]--

				if remaining[child] == 0 {
					ready = append(ready, child)
				}
			}
		}
	}

	// 确保所有已经启动的 Goroutine 均已退出。
	wg.Wait()

	return result, firstErr
}

func executeScheduledNode(
	ctx context.Context,
	node Node,
	input NodeInput,
) nodeExecutionResult {
	if err := ctx.Err(); err != nil {
		return nodeExecutionResult{
			id:  node.ID,
			err: err,
		}
	}

	output, err := node.Component.Invoke(ctx, input)

	if err == nil {
		err = ctx.Err()
	}

	return nodeExecutionResult{
		id:     node.ID,
		output: output,
		err:    err,
	}
}
