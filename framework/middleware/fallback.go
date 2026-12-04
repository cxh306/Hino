package middleware

import (
	"context"
	"errors"

	"hino/framework/runnable"
)

func WithFallback[I, O any](
	fallback runnable.Runnable[I, O],
	shouldFallback func(err error) bool,
) Middleware[I, O] {
	return func(
		next runnable.Runnable[I, O],
	) runnable.Runnable[I, O] {
		return runnable.RunnableFunc[I, O](
			func(ctx context.Context, input I) (O, error) {
				var zero O

				if err := ctx.Err(); err != nil {
					return zero, err
				}

				result, err := next.Invoke(ctx, input)
				if err == nil {
					return result, nil
				}

				if ctxErr := ctx.Err(); ctxErr != nil {
					return zero, ctxErr
				}

				if shouldFallback == nil ||
					!shouldFallback(err) {
					return result, err
				}

				if ctxErr := ctx.Err(); ctxErr != nil {
					return zero, ctxErr
				}

				fallbackResult, fallbackErr := fallback.Invoke(
					ctx,
					input,
				)
				if fallbackErr != nil {
					return fallbackResult, errors.Join(
						err,
						fallbackErr,
					)
				}

				return fallbackResult, nil
			},
		)
	}
}
