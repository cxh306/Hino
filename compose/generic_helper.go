package compose

import (
	"fmt"
	"reflect"

	"hino/schema"
)

type valueHandler func(any) (any, error)

type streamHandler func(streamReader) streamReader

type handlerPair struct {
	invoke    valueHandler
	transform streamHandler
}

type genericHelper struct {
	inputConverter  handlerPair
	outputConverter handlerPair

	inputZeroValue  func() any
	outputZeroValue func() any

	inputEmptyStream  func() streamReader
	outputEmptyStream func() streamReader
}

func newGenericHelper[I, O any]() *genericHelper {
	return &genericHelper{
		inputConverter: handlerPair{
			invoke:    defaultValueChecker[I],
			transform: defaultStreamConverter[I],
		},

		outputConverter: handlerPair{
			invoke:    defaultValueChecker[O],
			transform: defaultStreamConverter[O],
		},

		inputZeroValue:  zeroValueFromGeneric[I],
		outputZeroValue: zeroValueFromGeneric[O],

		inputEmptyStream:  emptyStreamFromGeneric[I],
		outputEmptyStream: emptyStreamFromGeneric[O],
	}
}

func defaultValueChecker[T any](
	value any,
) (any, error) {
	typed, ok := value.(T)

	if !ok {
		return nil, fmt.Errorf(
			"runtime type check failed: expected %v, got %T",
			reflect.TypeFor[T](),
			value,
		)
	}

	return typed, nil
}

func defaultStreamConverter[T any](
	reader streamReader,
) streamReader {
	converted := schema.StreamReaderWithConvert(
		reader.toAnyStreamReader(),
		func(value any) (T, error) {
			typed, ok := value.(T)

			if !ok {
				var zero T

				return zero, fmt.Errorf(
					"runtime type check failed: expected %v, got %T",
					reflect.TypeFor[T](),
					value,
				)
			}

			return typed, nil
		},
	)

	return packStreamReader(converted)
}

func zeroValueFromGeneric[T any]() any {
	var zero T
	return zero
}

func emptyStreamFromGeneric[T any]() streamReader {
	var zero T

	sr, sw := schema.Pipe[T](1)

	sw.Send(zero, nil)
	sw.Close()

	return packStreamReader(sr)
}
