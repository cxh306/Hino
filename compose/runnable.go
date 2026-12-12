package compose

import (
	"context"
	"fmt"
	"reflect"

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

type invoke func(
	ctx context.Context,
	input any,
	opts ...any,
) (any, error)

type transform func(
	ctx context.Context,
	input streamReader,
	opts ...any,
) (streamReader, error)

type composableRunnable struct {
	i invoke
	t transform

	inputType  reflect.Type
	outputType reflect.Type
	optionType reflect.Type

	*genericHelper
}

func isNilAssignableType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Chan,
		reflect.Func,
		reflect.Interface,
		reflect.Map,
		reflect.Ptr,
		reflect.Slice:
		return true

	default:
		return false
	}
}

func newUnexpectedInputTypeErr(
	expected, actual reflect.Type,
) error {
	return fmt.Errorf(
		"unexpected input type: expected %v, got %v",
		expected,
		actual,
	)
}

func (rp *runnablePacker[I, O, TOption]) toComposableRunnable() *composableRunnable {
	result := &composableRunnable{
		inputType:     reflect.TypeFor[I](),
		outputType:    reflect.TypeFor[O](),
		optionType:    reflect.TypeFor[TOption](),
		genericHelper: newGenericHelper[I, O](),
	}

	result.i = func(
		ctx context.Context,
		input any,
		opts ...any,
	) (any, error) {
		typed, ok := input.(I)

		if !ok {
			if input == nil &&
				isNilAssignableType(result.inputType) {
				var zero I
				typed = zero
			} else {
				panic(newUnexpectedInputTypeErr(
					result.inputType,
					reflect.TypeOf(input),
				))
			}
		}

		options, err := convertOption[TOption](opts...)

		if err != nil {
			return nil, err
		}

		return rp.Invoke(ctx, typed, options...)
	}

	result.t = func(
		ctx context.Context,
		input streamReader,
		opts ...any,
	) (streamReader, error) {
		typed, ok := unpackStreamReader[I](input)

		if !ok {
			var actual reflect.Type

			if input != nil {
				actual = input.getType()
			}

			panic(newUnexpectedInputTypeErr(
				reflect.TypeFor[*schema.StreamReader[I]](),
				actual,
			))
		}

		options, err := convertOption[TOption](opts...)

		if err != nil {
			return nil, err
		}

		output, err := rp.Transform(
			ctx, typed, options...,
		)

		if err != nil {
			return nil, err
		}

		return packStreamReader(output), nil
	}

	return result
}

func defaultImplConcatStreamReader[T any](
	sr *schema.StreamReader[T],
) (T, error) {
	result, err := concatStreamReader(sr)

	if err != nil {
		var zero T

		return zero, fmt.Errorf(
			"concat stream reader fail: %w",
			err,
		)
	}

	return result, nil
}
