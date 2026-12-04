package middleware

import (
	"context"
	"errors"
	"time"

	"hino/framework/runnable"
)

var ErrInvalidTimeout = errors.New("timeout must be greater than zero")

func WithTimeout[I, O any](
	timeout time.Duration,
) Middleware[I, O] {
	return func(
		next runnable.Runnable[I, O],
	) runnable.Runnable[I, O] {
		return runnable.RunnableFunc[I, O](
			func(ctx context.Context, input I) (O, error) {
				if timeout <= 0 {
					var zero O
					return zero, ErrInvalidTimeout
				}

				childCtx, cancel := context.WithTimeout(
					ctx,
					timeout,
				)
				defer cancel()

				return next.Invoke(childCtx, input)
			},
		)
	}
}
