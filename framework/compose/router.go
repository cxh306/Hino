package compose

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"hino/framework/runnable"
)

var (
	ErrNilSelector   = errors.New("selector is nil")
	ErrRouteNotFound = errors.New("route not found")
	ErrNilRoute      = errors.New("route component is nil")
)

type Selector[I any] func(
	ctx context.Context,
	input I,
) (string, error)

func Router[I, O any](
	selector Selector[I],
	routes map[string]runnable.Runnable[I, O],
) runnable.Runnable[I, O] {
	routes = maps.Clone(routes)

	return runnable.RunnableFunc[I, O](
		func(ctx context.Context, input I) (O, error) {
			var zero O

			if err := ctx.Err(); err != nil {
				return zero, err
			}

			if selector == nil {
				return zero, ErrNilSelector
			}

			name, err := selector(ctx, input)
			if err != nil {
				return zero, err
			}

			if err := ctx.Err(); err != nil {
				return zero, err
			}

			component, ok := routes[name]
			if !ok {
				return zero, fmt.Errorf(
					"%w: %q",
					ErrRouteNotFound,
					name,
				)
			}

			if component == nil {
				return zero, fmt.Errorf(
					"%w: %q",
					ErrNilRoute,
					name,
				)
			}

			return component.Invoke(ctx, input)
		},
	)
}
