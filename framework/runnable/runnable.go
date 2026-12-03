package runnable

import "context"

type Runnable[I, O any] interface {
	Invoke(ctx context.Context, input I) (O, error)
}
