package runnable

import (
	"context"
)

type RunnableFunc[I, O any] func(
	ctx context.Context,
	input I,
) (O, error)

func (f RunnableFunc[I, O]) Invoke(
	ctx context.Context,
	input I,
) (O, error) {
	return f(ctx, input)
}
