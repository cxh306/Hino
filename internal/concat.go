package internal

import (
	"fmt"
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

func ConcatItems[T any](items []T) (T, error) {
	var result T

	switch len(items) {
	case 0:
		return result, fmt.Errorf("empty concat input")
	case 1:
		return items[0], nil
	}

	v := reflect.ValueOf(items)

	var aggregated reflect.Value
	var err error

	if v.Type().Elem().Kind() == reflect.Map {
		aggregated, err = concatMaps(v)
	} else {
		aggregated, err = ConcatSliceValue(v)
	}

	if err != nil {
		return result, err
	}

	reflect.ValueOf(&result).Elem().Set(aggregated)

	return result, nil
}

func ConcatSliceValue(
	input reflect.Value,
) (reflect.Value, error) {
	typ := input.Type().Elem()

	switch input.Len() {
	case 0:
		return reflect.Value{},
			fmt.Errorf("empty concat input")
	case 1:
		return input.Index(0), nil
	}

	if fn := GetConcatFunc(typ); fn != nil {
		return fn(input)
	}

	var selected reflect.Value

	for i := 0; i < input.Len(); i++ {
		value := input.Index(i)

		if value.IsZero() {
			continue
		}

		if selected.IsValid() {
			return reflect.Value{}, fmt.Errorf(
				"cannot concat multiple non-zero values of type %s",
				typ,
			)
		}

		selected = value
	}

	if !selected.IsValid() {
		selected = reflect.Zero(typ)
	}

	return selected, nil
}

func concatMaps(
	input reflect.Value,
) (reflect.Value, error) {
	typ := input.Type().Elem()

	grouped := reflect.MakeMap(
		reflect.MapOf(
			typ.Key(),
			reflect.TypeFor[[]any](),
		),
	)

	result := reflect.MakeMap(typ)

	// 1. Group values by key.
	for i := 0; i < input.Len(); i++ {
		current := input.Index(i)

		for _, key := range current.MapKeys() {
			values := grouped.MapIndex(key)

			if !values.IsValid() {
				values = reflect.ValueOf([]any(nil))
			}

			value := current.MapIndex(key)

			values = reflect.Append(values, value)

			grouped.SetMapIndex(key, values)
		}
	}

	// 2. Aggregate each group.
	for _, key := range grouped.MapKeys() {
		values := grouped.MapIndex(key).
			Interface().([]any)

		nonNil := make([]any, 0, len(values))

		for _, value := range values {
			if value != nil {
				nonNil = append(nonNil, value)
			}
		}

		switch len(nonNil) {
		case 0:
			result.SetMapIndex(
				key,
				reflect.Zero(typ.Elem()),
			)
			continue

		case 1:
			result.SetMapIndex(
				key,
				reflect.ValueOf(nonNil[0]),
			)
			continue
		}

		typed, err := toSliceValue(nonNil)

		if err != nil {
			return reflect.Value{}, err
		}

		var merged reflect.Value

		if typed.Type().Elem().Kind() == reflect.Map {
			merged, err = concatMaps(typed)
		} else {
			merged, err = ConcatSliceValue(typed)
		}

		if err != nil {
			return reflect.Value{}, err
		}

		result.SetMapIndex(key, merged)
	}

	return result, nil
}
func toSliceValue(
	items []any,
) (reflect.Value, error) {
	if len(items) == 0 {
		return reflect.Value{},
			fmt.Errorf("empty slice")
	}

	typ := reflect.TypeOf(items[0])

	if typ == nil {
		return reflect.Value{},
			fmt.Errorf("nil element type")
	}

	result := reflect.MakeSlice(
		reflect.SliceOf(typ),
		len(items),
		len(items),
	)

	for i, item := range items {
		if reflect.TypeOf(item) != typ {
			return reflect.Value{}, fmt.Errorf(
				"unexpected element type: got %v, want %v",
				reflect.TypeOf(item), typ,
			)
		}

		result.Index(i).Set(
			reflect.ValueOf(item),
		)
	}

	return result, nil
}
