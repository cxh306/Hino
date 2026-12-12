package compose

import (
	"context"
	"errors"
	"fmt"
)

var ErrMaxRunSteps = errors.New(
	"maximum graph run steps exceeded",
)

func (g *compiledGraph[I, O]) resolveNextNode(
	ctx context.Context,
	current string,
	value any,
) (string, error) {
	if branch, exists := g.branches[current]; exists {
		next, err := branch.resolve(ctx, value)

		if err != nil {
			return "", fmt.Errorf(
				"branch after node %q failed: %w",
				current,
				err,
			)
		}

		return next, nil
	}

	next, exists := g.edges[current]

	if !exists {
		return "", fmt.Errorf(
			"node %q has no successor",
			current,
		)
	}

	return next, nil
}

func (g *compiledGraph[I, O]) run(
	ctx context.Context,
	input I,
	opts ...Option,
) (O, error) {
	var zero O

	if len(opts) != 0 {
		return zero, fmt.Errorf(
			"graph runtime options are not supported",
		)
	}

	// 每次运行创建独立的 Local State。
	if g.state != nil {
		ctx = g.state.newContext(ctx)
	}

	current := START
	var value any = input
	steps := 0

	for {
		next, err := g.resolveNextNode(
			ctx,
			current,
			value,
		)

		if err != nil {
			return zero, err
		}

		if next == END {
			break
		}

		if steps >= g.maxRunSteps {
			return zero, fmt.Errorf(
				"%w: limit=%d, next node=%q",
				ErrMaxRunSteps,
				g.maxRunSteps,
				next,
			)
		}

		// 调度边界的取消控制。
		if err := ctx.Err(); err != nil {
			return zero, err
		}

		node := g.nodes[next]

		// Node 内部负责执行 Pre/Post Handler。
		output, err := node.invoke(ctx, value)

		if err != nil {
			return zero, fmt.Errorf(
				"node %q execution failed: %w",
				next,
				err,
			)
		}

		value = output
		current = next
		steps++
	}

	return restoreValue[O](value)
}
