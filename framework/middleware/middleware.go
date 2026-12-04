package middleware

import "hino/framework/runnable"

type Middleware[I, O any] func(
	next runnable.Runnable[I, O],
) runnable.Runnable[I, O]

func Wrap[I, O any](
	component runnable.Runnable[I, O],
	middlewares ...Middleware[I, O],
) runnable.Runnable[I, O] {
	for i := len(middlewares) - 1; i >= 0; i-- {
		component = middlewares[i](component)
	}

	return component
}
