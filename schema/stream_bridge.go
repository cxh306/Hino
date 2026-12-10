package schema

import (
	"fmt"
	"io"
	"runtime/debug"
)

const bridgeStreamCapacity = 5

type reader[T any] interface {
	recv() (T, error)
	close()
}

type streamBridgePanicError struct {
	value any
	stack []byte
}

func (e *streamBridgePanicError) Error() string {
	return fmt.Sprintf(
		"stream bridge panic: %v\n%s",
		e.value,
		e.stack,
	)
}

func toStream[T any, R reader[T]](
	r R,
) *stream[T] {
	result := newStream[T](
		bridgeStreamCapacity,
	)

	go func() {
		defer func() {
			if p := recover(); p != nil {
				var zero T

				err := &streamBridgePanicError{
					value: p,
					stack: debug.Stack(),
				}

				result.send(zero, err)
			}

			result.closeSend()
			r.close()
		}()

		for {
			chunk, err := r.recv()

			if err == io.EOF {
				return
			}

			if result.send(chunk, err) {
				return
			}
		}
	}()

	return result
}
