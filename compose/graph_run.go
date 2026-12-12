package compose

import (
	"context"
	"fmt"
	"reflect"
)

func (g *compiledGraph[I, O]) run(
	ctx context.Context,
	input I,
	opts ...Option,
) (O, error) {
	var zero O

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	// 本节尚未实现组件级 Option 路由。
	if len(opts) != 0 {
		return zero, fmt.Errorf(
			"graph runtime options are not supported",
		)
	}

	var value any = input

	for _, step := range g.steps {
		if err := ctx.Err(); err != nil {
			return zero, err
		}

		output, err := step.node.cr.i(
			ctx,
			value,
		)

		if err != nil {
			return zero, fmt.Errorf(
				"node %q execution failed: %w",
				step.key,
				err,
			)
		}

		value = output
	}

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	// 处理合法的 nil 接口输出。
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
