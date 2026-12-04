package middleware

import (
	"context"
	"time"

	"hino/framework/runnable"
)

type TimingHandler func(
	ctx context.Context,
	duration time.Duration,
	err error,
)

func WithTiming[I, O any](
	handler TimingHandler,
) Middleware[I, O] {
	return func(
		next runnable.Runnable[I, O],
	) runnable.Runnable[I, O] {
		if handler == nil {
			return next
		}

		return runnable.RunnableFunc[I, O](
			func(ctx context.Context, input I) (O, error) {
				start := time.Now()

				result, err := next.Invoke(ctx, input)

				handler(ctx, time.Since(start), err)

				return result, err
			},
		)
	}
}
