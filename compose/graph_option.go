package compose

import (
	"context"
	"reflect"
)

type graphOptions struct {
	state *localStateSpec
}

type GraphOption func(*graphOptions)

func WithGenLocalState[S any](
	generate func(context.Context) S,
) GraphOption {
	if generate == nil {
		panic("state generator must not be nil")
	}

	spec := &localStateSpec{
		stateType: reflect.TypeFor[S](),

		generate: func(ctx context.Context) any {
			return generate(ctx)
		},
	}

	return func(opts *graphOptions) {
		opts.state = spec
	}
}
