package compose

import (
	"errors"
	"hino/internal"
	"hino/schema"
	"io"
)

// RegisterStreamChunkConcatFunc registers a custom
// concatenation function for a specific chunk type.
//
// Register during process initialization.
// Not thread-safe.
func RegisterStreamChunkConcatFunc[T any](
	fn func([]T) (T, error),
) {
	internal.RegisterStreamChunkConcatFunc(fn)
}

var emptyStreamConcatErr = errors.New(
	"stream reader is empty, concat fail",
)

func concatStreamReader[T any](
	sr *schema.StreamReader[T],
) (T, error) {
	return concatStreamReaderWithErrorFilter(sr, nil)
}

func concatStreamReaderWithErrorFilter[T any](
	sr *schema.StreamReader[T],
	ignoreError func(error) bool,
) (T, error) {
	defer sr.Close()

	var items []T
	var zero T

	for {
		chunk, err := sr.Recv()

		if err == nil {
			items = append(items, chunk)
			continue
		}

		if err == io.EOF {
			break
		}

		if _, ok := schema.GetSourceName(err); ok {
			continue
		}

		if ignoreError != nil && ignoreError(err) {
			break
		}

		return zero, newStreamReadError(err)
	}

	switch len(items) {
	case 0:
		return zero, emptyStreamConcatErr

	case 1:
		return items[0], nil
	}

	result, err := internal.ConcatItems(items)

	if err != nil {
		return zero, err
	}

	return result, nil
}
