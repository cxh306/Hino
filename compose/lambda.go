package compose

import (
	"context"

	"hino/schema"
)

type Lambda struct {
	executor *composableRunnable
}

type lambdaOption struct{}

type InvokeWOOpt[I, O any] func(
	ctx context.Context,
	input I,
) (O, error)

type StreamWOOpt[I, O any] func(
	ctx context.Context,
	input I,
) (*schema.StreamReader[O], error)

func InvokableLambda[I, O any](
	i InvokeWOOpt[I, O],
) *Lambda {
	if i == nil {
		panic("invoke function must not be nil")
	}

	wrapped := func(
		ctx context.Context,
		input I,
		opts ...lambdaOption,
	) (O, error) {
		return i(ctx, input)
	}

	packer := newRunnablePacker[I, O, lambdaOption](
		wrapped,
		nil,
		nil,
		nil,
		false,
	)

	return &Lambda{
		executor: packer.toComposableRunnable(),
	}
}

func StreamableLambda[I, O any](
	s StreamWOOpt[I, O],
) *Lambda {
	if s == nil {
		panic("stream function must not be nil")
	}

	wrapped := func(
		ctx context.Context,
		input I,
		opts ...lambdaOption,
	) (*schema.StreamReader[O], error) {
		return s(ctx, input)
	}

	packer := newRunnablePacker[I, O, lambdaOption](
		nil,
		wrapped,
		nil,
		nil,
		false,
	)

	return &Lambda{
		executor: packer.toComposableRunnable(),
	}
}
