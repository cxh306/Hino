package graph

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"sync"
)

var (
	ErrInvalidConcurrency = errors.New("max concurrent must be greater than zero")
	ErrSchedulerStalled   = errors.New("graph scheduler stalled")
)

type SchedulerConfig struct {
	MaxConcurrent int
	FailurePolicy FailurePolicy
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

	if err := config.FailurePolicy.Validate(); err != nil {
		return GraphResult{}, err
	}

	nodeCount := len(e.graph.nodes)

	result = newGraphResult(e.graph)

	// 保存 Continue 模式下的局部节点错误。
	nodeErrors := make(map[string]error)

	defer func() {
		runErr = errors.Join(
			runErr,
			collectNodeErrors(e.graph, nodeErrors),
			result.finishUnfinished(),
		)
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

	// Succeeded + Failed + Skipped
	settled := 0

	// 仅保存导致全局终止的错误。
	var firstErr error

	stop := func(err error) {
		if firstErr != nil {
			return
		}

		firstErr = err

		cancel()
	}

	// 解析节点出边，并更新 Ready Queue。
	resolve := func(id string, output any) error {
		newReady, err := routing.resolveOutgoing(
			childCtx,
			e.graph,
			result.NodeStates[id],
			output,
		)
		if err != nil {
			return err
		}

		ready = append(ready, newReady...)

		return nil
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

			decision, err := routing.inspectDependencies(
				e.graph,
				id,
			)
			if err != nil {
				stop(err)
				break
			}

			// 当前节点不满足执行条件。
			if !decision.ShouldExecute {
				skipErr := decision.skipError(id)

				if err := result.finishNode(
					id,
					NodeSkipped,
					skipErr,
				); err != nil {
					stop(err)
					break
				}

				settled++

				// 根据 NodeState 区分正常跳过和失败传播。
				if err := resolve(id, nil); err != nil {
					stop(err)
					break
				}

				continue
			}

			// 只传递 Active 入边对应的输出。
			input, err := buildNodeInput(
				decision.ActiveDependencies,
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
		// Termination
		// ============================

		if running == 0 {
			if firstErr != nil {
				break
			}

			if err := ctx.Err(); err != nil {
				stop(err)
				break
			}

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
			execution := <-completed

			running--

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

			// 父 Context 取消优先于节点结果。
			if err := ctx.Err(); err != nil {
				stateErr := result.finishNode(
					execution.id,
					NodeCanceled,
					err,
				)

				stop(errors.Join(err, stateErr))

				continue
			}

			// ========================
			// Node Failed
			// ========================

			if execution.err != nil {
				nodeErr := fmt.Errorf(
					"execute node %q: %w",
					execution.id,
					execution.err,
				)

				if err := result.finishNode(
					execution.id,
					NodeFailed,
					execution.err,
				); err != nil {
					stop(errors.Join(nodeErr, err))
					continue
				}

				settled++

				// Fail-Fast：取消整个 Graph。
				if config.FailurePolicy == FailureFailFast {
					stop(nodeErr)
					continue
				}

				// Continue：保存局部错误，不取消其他节点。
				nodeErrors[execution.id] = nodeErr

				// 解析失败节点的出边。
				if err := resolve(
					execution.id,
					nil,
				); err != nil {
					stop(err)
				}

				continue
			}

			// ========================
			// Node Succeeded
			// ========================

			if err := result.commitNode(
				execution.id,
				execution.output,
			); err != nil {
				stop(err)
				continue
			}

			settled++

			if err := resolve(
				execution.id,
				execution.output,
			); err != nil {
				stop(err)
				continue
			}
		}
	}

	wg.Wait()

	// defer 负责汇总局部节点错误，
	// 并将剩余未执行节点标记为 Skipped。
	return result, firstErr
}

// executeScheduledNode 是统一的节点执行入口，
// 负责节点 Context 及 Panic Recovery。
func executeScheduledNode(
	ctx context.Context,
	node Node,
	input NodeInput,
) (result nodeExecutionResult) {
	result.id = node.ID

	// 将节点 Panic 转换为普通执行错误。
	defer func() {
		if recovered := recover(); recovered != nil {
			result.output = nil

			result.err = fmt.Errorf(
				"%w: node=%q panic=%v\n%s",
				ErrNodePanic,
				node.ID,
				recovered,
				debug.Stack(),
			)
		}
	}()

	nodeCtx, cancel := withNodeContext(
		ctx,
		node.ID,
	)
	defer cancel()

	if err := nodeCtx.Err(); err != nil {
		result.err = err
		return result
	}

	result.output, result.err = node.Component.Invoke(
		nodeCtx,
		input,
	)

	if result.err == nil {
		result.err = nodeCtx.Err()
	}

	return result
}
