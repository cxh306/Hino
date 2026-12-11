package schema

import (
	"errors"
	"io"
)

// ErrNoValue tells the conversion reader to skip
// the current element and continue reading.
var ErrNoValue = errors.New("no value")

// ============================
// Convert Options
// ============================

type convertOptions struct {
	ErrWrapper func(error) error
	OnEOF      func() (any, error)
}

type ConvertOption func(*convertOptions)

// WithErrWrapper handles non-EOF upstream errors.
func WithErrWrapper(
	wrapper func(error) error,
) ConvertOption {
	return func(o *convertOptions) {
		o.ErrWrapper = wrapper
	}
}

// WithOnEOF registers a callback to be invoked
// once when the underlying reader reaches EOF.
func WithOnEOF(
	fn func() (any, error),
) ConvertOption {
	return func(o *convertOptions) {
		o.OnEOF = fn
	}
}

// ============================
// Internal Convert Reader
// ============================

type streamReaderWithConvert[T any] struct {
	sr iStreamReader

	convert func(any) (T, error)

	errWrapper func(error) error

	onEOF   func() (T, error)
	eofDone bool
}

// ============================
// Constructor
// ============================

func newStreamReaderWithConvert[T any](
	origin iStreamReader,
	convert func(any) (T, error),
	opts ...ConvertOption,
) *StreamReader[T] {

	options := &convertOptions{}

	for _, apply := range opts {
		if apply != nil {
			apply(options)
		}
	}

	reader := &streamReaderWithConvert[T]{
		sr:         origin,
		convert:    convert,
		errWrapper: options.ErrWrapper,
	}

	if options.OnEOF != nil {
		callback := options.OnEOF

		reader.onEOF = func() (T, error) {
			value, err := callback()

			var zero T

			if err != nil {
				return zero, err
			}

			if value == nil {
				return zero, nil
			}

			return value.(T), nil
		}
	}

	return &StreamReader[T]{
		typ: readerTypeWithConvert,
		srw: reader,
	}
}

// ============================
// Public API
// ============================

func StreamReaderWithConvert[T, D any](
	sr *StreamReader[T],
	convert func(T) (D, error),
	opts ...ConvertOption,
) *StreamReader[D] {
	adapter := func(value any) (D, error) {
		if value == nil {
			var zero T
			return convert(zero)
		}
		return convert(value.(T))
	}
	return newStreamReaderWithConvert[D](sr, adapter, opts...)
}

// ============================
// Internal Reader API
// ============================

func (srw *streamReaderWithConvert[T]) recv() (T, error) {
	for {
		value, upstreamErr := srw.sr.recvAny()

		if upstreamErr != nil {
			var zero T

			if upstreamErr == io.EOF {
				if srw.onEOF != nil && !srw.eofDone {
					srw.eofDone = true

					output, callbackErr := srw.onEOF()

					if callbackErr != io.EOF {
						return output, callbackErr
					}
				}

				return zero, io.EOF
			}

			if srw.errWrapper != nil {
				upstreamErr = srw.errWrapper(upstreamErr)

				if upstreamErr == nil {
					continue
				}
			}

			return zero, upstreamErr
		}

		output, convertErr := srw.convert(value)

		if errors.Is(convertErr, ErrNoValue) {
			continue
		}

		return output, convertErr
	}
}

func (srw *streamReaderWithConvert[T]) close() {
	srw.sr.Close()
}

func (srw *streamReaderWithConvert[T]) toStream() *stream[T] {
	return toStream[T](srw)
}
