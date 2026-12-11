package internal

import (
	"reflect"
	"strings"
	"time"
)

var concatFuncs = map[reflect.Type]any{
	reflect.TypeFor[string]():        concatStrings,
	reflect.TypeFor[int]():           useLast[int],
	reflect.TypeFor[int8]():          useLast[int8],
	reflect.TypeFor[int16]():         useLast[int16],
	reflect.TypeFor[int32]():         useLast[int32],
	reflect.TypeFor[int64]():         useLast[int64],
	reflect.TypeFor[uint]():          useLast[uint],
	reflect.TypeFor[uint8]():         useLast[uint8],
	reflect.TypeFor[uint16]():        useLast[uint16],
	reflect.TypeFor[uint32]():        useLast[uint32],
	reflect.TypeFor[uint64]():        useLast[uint64],
	reflect.TypeFor[float32]():       useLast[float32],
	reflect.TypeFor[float64]():       useLast[float64],
	reflect.TypeFor[bool]():          useLast[bool],
	reflect.TypeFor[time.Time]():     useLast[time.Time],
	reflect.TypeFor[time.Duration](): useLast[time.Duration],
}

func useLast[T any](items []T) (T, error) {
	return items[len(items)-1], nil
}

func concatStrings(items []string) (string, error) {
	var size int

	for _, item := range items {
		size += len(item)
	}

	var b strings.Builder
	b.Grow(size)

	for _, item := range items {
		b.WriteString(item)
	}

	return b.String(), nil
}

// Register at process initialization.
// Not thread-safe.
func RegisterStreamChunkConcatFunc[T any](
	fn func([]T) (T, error),
) {
	concatFuncs[reflect.TypeFor[T]()] = fn
}

func GetConcatFunc(
	typ reflect.Type,
) func(reflect.Value) (reflect.Value, error) {
	fn, ok := concatFuncs[typ]
	if !ok {
		return nil
	}
	return func(input reflect.Value) (reflect.Value, error) {
		results := reflect.ValueOf(fn).Call([]reflect.Value{input})

		var err error
		if !results[1].IsNil() {
			err = results[1].Interface().(error)
		}
		return results[0], err
	}
}
