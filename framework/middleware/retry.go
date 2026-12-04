package middleware

import (
	"context"
	"errors"
	"time"

	"hino/framework/runnable"
)

var ErrInvalidRetryConfig = errors.New("invalid retry config")

type RetryConfig struct {
	MaxAttempts int
	Backoff     time.Duration
	ShouldRetry func(err error) bool
}

func WithRetry[I, O any](
	config RetryConfig,
) Middleware[I, O] {
	return func(
		next runnable.Runnable[I, O],
	) runnable.Runnable[I, O] {
		return runnable.RunnableFunc[I, O](
			func(ctx context.Context, input I) (O, error) {
				var zero O

				if config.MaxAttempts <= 0 || config.Backoff < 0 {
					return zero, ErrInvalidRetryConfig
				}

				for attempt := 1; ; attempt++ {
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

					if attempt >= config.MaxAttempts {
						return result, err
					}

					if config.ShouldRetry == nil ||
						!config.ShouldRetry(err) {
						return result, err
					}

					if err := waitBackoff(ctx, config.Backoff); err != nil {
						return zero, err
					}
				}
			},
		)
	}
}

func waitBackoff(
	ctx context.Context,
	duration time.Duration,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if duration == 0 {
		return nil
	}

	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-timer.C:
		return ctx.Err()

	case <-ctx.Done():
		return ctx.Err()
	}
}
