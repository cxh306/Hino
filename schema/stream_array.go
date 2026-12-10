package schema

import (
	"io"
)

// arrayReader 将已有 Slice 封装为顺序读取的数据源。
type arrayReader[T any] struct {
	arr   []T
	index int
}

// StreamReaderFromArray 创建数组类型的 StreamReader。
func StreamReaderFromArray[T any](
	arr []T,
) *StreamReader[T] {
	return &StreamReader[T]{
		typ: readerTypeArray,
		ar: &arrayReader[T]{
			arr: arr,
		},
	}
}

func (ar *arrayReader[T]) recv() (T, error) {
	// 实现游标读取与 EOF 判断。
	if ar.index >= len(ar.arr) {
		var zero T
		return zero, io.EOF
	}
	v := ar.arr[ar.index]
	ar.index++
	return v, nil
}

func (ar *arrayReader[T]) copy(n int) []*arrayReader[T] {
	result := make([]*arrayReader[T], n)

	for i := range result {
		result[i] = &arrayReader[T]{
			arr:   ar.arr,
			index: ar.index,
		}
	}

	return result
}

func arrToStream[T any](arr []T) *stream[T] {
	s := newStream[T](len(arr))

	for _, value := range arr {
		s.send(value, nil)
	}

	s.closeSend()
	return s
}

func (ar *arrayReader[T]) toStream() *stream[T] {
	return arrToStream(ar.arr[ar.index:])
}
