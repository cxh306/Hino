package compose

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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

		// 取消后不再调度新的业务节点。
		if err := ctx.Err(); err != nil {
			return zero, err
		}

		node := g.nodes[next]

		output, err := node.cr.i(
			ctx,
			value,
		)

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

	if value == nil &&
		isNilAssignableType(reflect.TypeFor[O]()) {
		return zero, nil
	}

	output, ok := value.(O)

	if !ok {
		return zero, fmt.Errorf(
			"unexpected graph output type: "+
				"expected %v, got %T",
			reflect.TypeFor[O](),
			value,
		)
	}

	return output, nil
}
