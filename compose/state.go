package compose

import (
	"context"
	"fmt"
	"reflect"
)

type stateKey struct{}

type localStateSpec struct {
	stateType reflect.Type
	generate  func(context.Context) any
}

type localState struct {
	stateType reflect.Type
	value     any
}

func (s *localStateSpec) newContext(
	ctx context.Context,
) context.Context {
	return context.WithValue(
		ctx,
		stateKey{},
		&localState{
			stateType: s.stateType,
			value:     s.generate(ctx),
		},
	)
}

func getState[S any](
	ctx context.Context,
) (S, error) {
	var zero S

	state, ok := ctx.Value(
		stateKey{},
	).(*localState)

	if !ok || state == nil {
		return zero, fmt.Errorf(
			"graph local state is not initialized",
		)
	}

	expected := reflect.TypeFor[S]()

	if state.stateType != expected {
		return zero, fmt.Errorf(
			"unexpected state type: expected %v, got %v",
			expected,
			state.stateType,
		)
	}

	return restoreValue[S](state.value)
}

func ProcessState[S any](
	ctx context.Context,
	handler func(context.Context, S) error,
) error {
	state, err := getState[S](ctx)

	if err != nil {
		return err
	}

	return handler(ctx, state)
}

type StatePreHandler[I, S any] func(
	ctx context.Context,
	input I,
	state S,
) (I, error)

type StatePostHandler[O, S any] func(
	ctx context.Context,
	output O,
	state S,
) (O, error)

type stateHandler struct {
	dataType  reflect.Type
	stateType reflect.Type

	invoke func(
		ctx context.Context,
		input any,
	) (any, error)
}

func restoreValue[T any](
	value any,
) (T, error) {
	typed, ok := value.(T)

	if ok {
		return typed, nil
	}

	var zero T

	if value == nil &&
		isNilAssignableType(reflect.TypeFor[T]()) {
		return zero, nil
	}

	return zero, fmt.Errorf(
		"unexpected value type: expected %v, got %T",
		reflect.TypeFor[T](),
		value,
	)
}

func newStateHandler[T, S any](
	handler func(context.Context, T, S) (T, error),
) *stateHandler {
	if handler == nil {
		panic("state handler must not be nil")
	}

	return &stateHandler{
		dataType:  reflect.TypeFor[T](),
		stateType: reflect.TypeFor[S](),

		invoke: func(
			ctx context.Context,
			input any,
		) (any, error) {
			typed, err := restoreValue[T](input)

			if err != nil {
				return nil, err
			}

			var output T

			err = ProcessState[S](
				ctx,
				func(ctx context.Context, state S) error {
					var handlerErr error

					output, handlerErr = handler(
						ctx,
						typed,
						state,
					)

					return handlerErr
				},
			)

			if err != nil {
				return nil, err
			}

			return output, nil
		},
	}
}
