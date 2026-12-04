package callback

import (
	"context"
	"slices"
	"time"

	"hino/framework/middleware"
	"hino/framework/runnable"
)

func WithCallback[I, O any](
	component string,
	callbacks ...Callback,
) middleware.Middleware[I, O] {
	callbacks = slices.Clone(callbacks)

	return func(
		next runnable.Runnable[I, O],
	) runnable.Runnable[I, O] {
		if len(callbacks) == 0 {
			return next
		}

		return runnable.RunnableFunc[I, O](
			func(ctx context.Context, input I) (O, error) {
				dispatch(ctx, Event{
					Component: component,
					Type:      EventStart,
					Timestamp: time.Now(),
				}, callbacks)

				start := time.Now()

				result, err := next.Invoke(ctx, input)

				end := time.Now()

				event := Event{
					Component: component,
					Type:      EventSuccess,
					Timestamp: end,
					Duration:  end.Sub(start),
					Err:       err,
				}

				if err != nil {
					event.Type = EventError
				}

				dispatch(ctx, event, callbacks)

				return result, err
			},
		)
	}
}
