package compose

import (
	"fmt"
	"reflect"

	"hino/schema"
)

type streamReader interface {
	copy(n int) []streamReader
	getType() reflect.Type
	getChunkType() reflect.Type
	merge([]streamReader) streamReader
	withKey(string) streamReader
	close()
	toAnyStreamReader() *schema.StreamReader[any]
	mergeWithNames([]streamReader, []string) streamReader
}

type streamReaderPacker[T any] struct {
	sr *schema.StreamReader[T]
}

func (p streamReaderPacker[T]) close() {
	p.sr.Close()
}

func (p streamReaderPacker[T]) copy(n int) []streamReader {
	result := make([]streamReader, n)
	readers := p.sr.Copy(n)

	for i := range result {
		result[i] = packStreamReader(readers[i])
	}

	return result
}

func (p streamReaderPacker[T]) getType() reflect.Type {
	return reflect.TypeOf(p.sr)
}

func (p streamReaderPacker[T]) getChunkType() reflect.Type {
	return reflect.TypeFor[T]()
}

func (p streamReaderPacker[T]) toStreamReaders(
	readers []streamReader,
) []*schema.StreamReader[T] {
	result := make(
		[]*schema.StreamReader[T],
		len(readers)+1,
	)

	result[0] = p.sr

	for i, reader := range readers {
		sr, ok := unpackStreamReader[T](reader)

		if !ok {
			panic(fmt.Errorf(
				"cannot merge stream of %v into stream of %v",
				reader.getChunkType(),
				reflect.TypeFor[T](),
			))
		}

		result[i+1] = sr
	}

	return result
}

func (p streamReaderPacker[T]) merge(
	readers []streamReader,
) streamReader {
	return packStreamReader(
		schema.MergeStreamReaders(
			p.toStreamReaders(readers),
		),
	)
}

func (p streamReaderPacker[T]) mergeWithNames(
	readers []streamReader,
	names []string,
) streamReader {
	return packStreamReader(
		schema.InternalMergeNamedStreamReaders(
			p.toStreamReaders(readers),
			names,
		),
	)
}

func (p streamReaderPacker[T]) withKey(
	key string,
) streamReader {
	converted := schema.StreamReaderWithConvert(
		p.sr,
		func(chunk T) (map[string]any, error) {
			return map[string]any{
				key: chunk,
			}, nil
		},
	)

	return packStreamReader(converted)
}

func (p streamReaderPacker[T]) toAnyStreamReader() *schema.StreamReader[any] {
	return schema.StreamReaderWithConvert(
		p.sr,
		func(chunk T) (any, error) {
			return chunk, nil
		},
	)
}

func packStreamReader[T any](
	sr *schema.StreamReader[T],
) streamReader {
	return streamReaderPacker[T]{sr: sr}
}

func unpackStreamReader[T any](
	reader streamReader,
) (*schema.StreamReader[T], bool) {
	if reader == nil {
		return nil, false
	}

	if packed, ok := reader.(streamReaderPacker[T]); ok {
		return packed.sr, true
	}

	if reflect.TypeFor[T]().Kind() != reflect.Interface {
		return nil, false
	}

	converted := schema.StreamReaderWithConvert(
		reader.toAnyStreamReader(),
		func(value any) (T, error) {
			if value == nil {
				var zero T
				return zero, nil
			}

			return value.(T), nil
		},
	)

	return converted, true
}

var _ streamReader = streamReaderPacker[string]{}
