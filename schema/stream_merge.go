package schema

import (
	"errors"
	"fmt"
	"io"
	"reflect"
)

// ============================
// Source EOF
// ============================

type SourceEOF struct {
	sourceName string
}

func (e *SourceEOF) Error() string {
	return fmt.Sprintf(
		"EOF from source stream: %s",
		e.sourceName,
	)
}

func GetSourceName(err error) (string, bool) {
	var sourceErr *SourceEOF

	if errors.As(err, &sourceErr) {
		return sourceErr.sourceName, true
	}

	return "", false
}

// ============================
// MultiStreamReader
// ============================

type multiStreamReader[T any] struct {
	sts []*stream[T]

	itemsCases []reflect.SelectCase

	nonClosed []int

	sourceReaderNames []string
}

func newMultiStreamReader[T any](
	sts []*stream[T],
) *multiStreamReader[T] {
	var cases []reflect.SelectCase

	// Reflection cases are only required for
	// the general selection path.
	if len(sts) > maxSelectNum {
		cases = make(
			[]reflect.SelectCase,
			len(sts),
		)

		for i, st := range sts {
			cases[i] = reflect.SelectCase{
				Dir:  reflect.SelectRecv,
				Chan: reflect.ValueOf(st.items),
			}
		}
	}

	nonClosed := make([]int, len(sts))

	for i := range nonClosed {
		nonClosed[i] = i
	}

	return &multiStreamReader[T]{
		sts:        sts,
		itemsCases: cases,
		nonClosed:  nonClosed,
	}
}

func (msr *multiStreamReader[T]) recv() (T, error) {
	for len(msr.nonClosed) > 0 {
		var chosen int
		var ok bool
		if len(msr.nonClosed) > maxSelectNum {
			var value reflect.Value

			chosen, value, ok = reflect.Select(
				msr.itemsCases,
			)

			if ok {
				item := value.Interface().(streamItem[T])
				return item.chunk, item.err
			}

			// 在反射路径中，耗尽的 Channel 必须被禁用
			msr.itemsCases[chosen].Chan = reflect.Value{}
		} else {
			var item *streamItem[T]

			chosen, item, ok = receiveN(
				msr.nonClosed,
				msr.sts,
			)

			if ok {
				return item.chunk, item.err
			}
		}

		msr.removeClosed(chosen)

		if len(msr.sourceReaderNames) > 0 {
			var zero T

			return zero, &SourceEOF{
				sourceName: msr.sourceReaderNames[chosen],
			}
		}
	}

	var zero T
	return zero, io.EOF
}

func (msr *multiStreamReader[T]) removeClosed(
	chosen int,
) {
	for i, index := range msr.nonClosed {
		if index == chosen {
			msr.nonClosed = append(
				msr.nonClosed[:i],
				msr.nonClosed[i+1:]...,
			)

			return
		}
	}
}

func (msr *multiStreamReader[T]) nonClosedStreams() []*stream[T] {
	result := make(
		[]*stream[T],
		len(msr.nonClosed),
	)

	for i, index := range msr.nonClosed {
		result[i] = msr.sts[index]
	}

	return result
}

func (msr *multiStreamReader[T]) close() {
	// Close every source, not only active sources.
	for _, st := range msr.sts {
		st.closeRecv()
	}
}

func (msr *multiStreamReader[T]) toStream() *stream[T] {
	return toStream[T](msr)
}

// ============================
// Ordinary Merge
// ============================

func MergeStreamReaders[T any](
	srs []*StreamReader[T],
) *StreamReader[T] {
	switch len(srs) {
	case 0:
		return nil
	case 1:
		return srs[0]
	}

	var arr []T
	var ss []*stream[T]
	automatic := false

	for _, sr := range srs {
		automatic = sr.transferAutomaticClose() || automatic
		switch sr.typ {
		case readerTypeStream:
			ss = append(ss, sr.st)

		case readerTypeArray:
			arr = append(
				arr,
				sr.ar.arr[sr.ar.index:]...,
			)

		case readerTypeMultiStream:
			ss = append(
				ss,
				sr.msr.nonClosedStreams()...,
			)

		case readerTypeWithConvert:
			ss = append(ss, sr.srw.toStream())

		case readerTypeChild:
			ss = append(ss, sr.csr.toStream())

		default:
			panic("impossible")
		}
	}

	if len(ss) == 0 {
		return StreamReaderFromArray(arr)
	}

	if len(arr) > 0 {
		ss = append(ss, arrToStream(arr))
	}

	result := &StreamReader[T]{typ: readerTypeMultiStream, msr: newMultiStreamReader(ss)}
	if automatic {
		result.SetAutomaticClose()
	}
	return result
}

// ============================
// Named Merge
// ============================

func MergeNamedStreamReaders[T any](
	srs map[string]*StreamReader[T],
) *StreamReader[T] {
	if len(srs) == 0 {
		return nil
	}

	readers := make(
		[]*StreamReader[T],
		len(srs),
	)

	names := make([]string, len(srs))

	i := 0

	for name, sr := range srs {
		readers[i] = sr
		names[i] = name
		i++
	}

	return InternalMergeNamedStreamReaders(
		readers,
		names,
	)
}

func InternalMergeNamedStreamReaders[T any](
	srs []*StreamReader[T],
	names []string,
) *StreamReader[T] {
	ss := make([]*stream[T], len(srs))
	automatic := false

	for i, sr := range srs {
		automatic = sr.transferAutomaticClose() || automatic
		ss[i] = sr.toStream()
	}

	msr := newMultiStreamReader(ss)
	msr.sourceReaderNames = names

	result := &StreamReader[T]{typ: readerTypeMultiStream, msr: msr}
	if automatic {
		result.SetAutomaticClose()
	}
	return result
}
