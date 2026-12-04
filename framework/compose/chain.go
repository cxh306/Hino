package compose

import (
	"context"

	"hino/framework/runnable"
)

func Then[A, B, C any](
	first runnable.Runnable[A, B],
	second runnable.Runnable[B, C],
) runnable.Runnable[A, C] {
	return runnable.RunnableFunc[A, C](
		func(ctx context.Context, input A) (C, error) {
			result, err := first.Invoke(ctx, input)
			if err != nil {
				var zero C
				return zero, err
			}

			return second.Invoke(ctx, result)
		},
	)
}
