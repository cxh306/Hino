package compose

import (
	"context"

	"hino/schema"
)

type Runnable[I, O any] interface {
	Invoke(
		ctx context.Context,
		input I,
		opts ...Option,
	) (output O, err error)

	Stream(
		ctx context.Context,
		input I,
		opts ...Option,
	) (output *schema.StreamReader[O], err error)

	Collect(
		ctx context.Context,
		input *schema.StreamReader[I],
		opts ...Option,
	) (output O, err error)

	Transform(
		ctx context.Context,
		input *schema.StreamReader[I],
		opts ...Option,
	) (output *schema.StreamReader[O], err error)
}

type Invoke[I, O, TOption any] func(
	ctx context.Context,
	input I,
	opts ...TOption,
) (output O, err error)

type Stream[I, O, TOption any] func(
	ctx context.Context,
	input I,
	opts ...TOption,
) (output *schema.StreamReader[O], err error)

type Collect[I, O, TOption any] func(
	ctx context.Context,
	input *schema.StreamReader[I],
	opts ...TOption,
) (output O, err error)

type Transform[I, O, TOption any] func(
	ctx context.Context,
	input *schema.StreamReader[I],
	opts ...TOption,
) (output *schema.StreamReader[O], err error)

type runnablePacker[I, O, TOption any] struct {
	i Invoke[I, O, TOption]
	s Stream[I, O, TOption]
	c Collect[I, O, TOption]
	t Transform[I, O, TOption]
}

func (rp *runnablePacker[I, O, TOption]) Invoke(
	ctx context.Context,
	input I,
	opts ...TOption,
) (O, error) {
	return rp.i(ctx, input, opts...)
}

func (rp *runnablePacker[I, O, TOption]) Stream(
	ctx context.Context,
	input I,
	opts ...TOption,
) (*schema.StreamReader[O], error) {
	return rp.s(ctx, input, opts...)
}

func (rp *runnablePacker[I, O, TOption]) Collect(
	ctx context.Context,
	input *schema.StreamReader[I],
	opts ...TOption,
) (O, error) {
	return rp.c(ctx, input, opts...)
}

func (rp *runnablePacker[I, O, TOption]) Transform(
	ctx context.Context,
	input *schema.StreamReader[I],
	opts ...TOption,
) (*schema.StreamReader[O], error) {
	return rp.t(ctx, input, opts...)
}

var _ Runnable[string, string] = (*runnablePacker[string, string, Option])(nil)
