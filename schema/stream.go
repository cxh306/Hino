package schema

import (
	"errors"
	"io"
	"runtime"
	"sync/atomic"
)

var ErrRecvAfterClosed = errors.New("recv after stream closed")

type readerType int

const (
	readerTypeStream readerType = iota
	readerTypeArray
	readerTypeMultiStream
	readerTypeWithConvert
	readerTypeChild
)

// ============================
// 内部数据结构
// ============================

// streamItem 表示一次流式传输的数据和错误。
type streamItem[T any] struct {
	chunk T
	err   error
}

// stream 是单生产者、单消费者的底层流。
type stream[T any] struct {
	items          chan streamItem[T]
	closed         chan struct{}
	automaticClose bool
	closedFlag     uint32
}

// ============================
// 公开 Reader / Writer
// ============================

type StreamWriter[T any] struct {
	stm *stream[T]
}

type StreamReader[T any] struct {
	typ            readerType
	automaticClose bool

	st  *stream[T]
	ar  *arrayReader[T]
	csr *childStreamReader[T]
	srw *streamReaderWithConvert[T]
	msr *multiStreamReader[T]
}

// ============================
// 构造函数
// ============================

func newStream[T any](capacity int) *stream[T] {
	return &stream[T]{
		items:  make(chan streamItem[T], capacity),
		closed: make(chan struct{}),
	}
}

func (s *stream[T]) asReader() *StreamReader[T] {
	return &StreamReader[T]{
		typ: readerTypeStream,
		st:  s,
	}
}

func Pipe[T any](capacity int) (
	*StreamReader[T],
	*StreamWriter[T],
) {
	stm := newStream[T](capacity)

	return stm.asReader(), &StreamWriter[T]{
		stm: stm,
	}
}

// ============================
// Writer API
// ============================

func (sw *StreamWriter[T]) Send(
	chunk T,
	err error,
) (closed bool) {
	return sw.stm.send(chunk, err)
}

// Done closes when the consumer closes its reader. Producers can use it
// to cancel blocking external I/O even when no chunk is being sent.
func (sw *StreamWriter[T]) Done() <-chan struct{} { return sw.stm.closed }

func (sw *StreamWriter[T]) Close() {
	sw.stm.closeSend()
}

// ============================
// Reader API
// ============================

func (sr *StreamReader[T]) Recv() (T, error) {
	defer runtime.KeepAlive(sr)
	switch sr.typ {
	case readerTypeStream:
		return sr.st.recv()
	case readerTypeArray:
		return sr.ar.recv()
	case readerTypeChild:
		return sr.csr.recv()
	case readerTypeWithConvert:
		return sr.srw.recv()
	case readerTypeMultiStream:
		return sr.msr.recv()
	default:
		panic("impossible")

	}
}

func (sr *StreamReader[T]) Close() {
	switch sr.typ {
	case readerTypeStream:
		sr.st.closeRecv()
	case readerTypeArray:

	case readerTypeChild:
		sr.csr.close()
	case readerTypeWithConvert:
		sr.srw.close()
	case readerTypeMultiStream:
		sr.msr.close()
	default:
		panic("impossible")
	}
}

// ============================
// 核心实现
// ============================

func (s *stream[T]) send(
	chunk T,
	err error,
) (closed bool) {
	select {
	case <-s.closed:
		return true
	default:
		select {
		case <-s.closed:
			return true
		case s.items <- streamItem[T]{chunk, err}:
			return false
		}
	}
}

func (s *stream[T]) recv() (chunk T, err error) {
	item, ok := <-s.items
	if !ok {
		return chunk, io.EOF
	}

	return item.chunk, item.err
}

// ============================
// 生命周期控制
// ============================

func (s *stream[T]) closeSend() {
	close(s.items)
}

func (s *stream[T]) closeRecv() {
	if s.automaticClose && !atomic.CompareAndSwapUint32(&s.closedFlag, 0, 1) {
		return
	}
	close(s.closed)
}

// Copy creates independent readers from the original stream.
// The caller must no longer consume or close the original
// reader after ownership has been transferred.
func (sr *StreamReader[T]) Copy(n int) []*StreamReader[T] {
	if n < 2 {
		return []*StreamReader[T]{sr}
	}

	if sr.typ == readerTypeArray {
		result := make([]*StreamReader[T], n)

		for i, ar := range sr.ar.copy(n) {
			result[i] = &StreamReader[T]{
				typ: readerTypeArray,
				ar:  ar,
			}
		}

		return result
	}

	return copyStreamReaders(sr, n)
}

type iStreamReader interface {
	recvAny() (any, error)
	copyAny(int) []iStreamReader
	Close()
	SetAutomaticClose()
}

func (sr *StreamReader[T]) recvAny() (any, error) {
	return sr.Recv()
}

func (sr *StreamReader[T]) copyAny(n int) []iStreamReader {
	copies := sr.Copy(n)

	result := make([]iStreamReader, len(copies))

	for i, child := range copies {
		result[i] = child
	}

	return result
}

func (sr *StreamReader[T]) toStream() *stream[T] {
	switch sr.typ {
	case readerTypeStream:
		return sr.st
	case readerTypeArray:
		return sr.ar.toStream()
	case readerTypeMultiStream:
		return sr.msr.toStream()
	case readerTypeWithConvert:
		return sr.srw.toStream()
	case readerTypeChild:
		return sr.csr.toStream()
	default:
		panic("impossible")
	}
}

// SetAutomaticClose enables automatic release of abandoned readers. Call before
// sharing or consuming the reader; configuration is not concurrency safe.
func (sr *StreamReader[T]) SetAutomaticClose() {
	if sr.automaticClose {
		return
	}
	sr.automaticClose = true
	switch sr.typ {
	case readerTypeArray:
		return
	case readerTypeStream:
		sr.st.automaticClose = true
	case readerTypeMultiStream:
		for _, st := range sr.msr.sts {
			st.automaticClose = true
		}
	case readerTypeWithConvert:
		sr.srw.sr.SetAutomaticClose()
	case readerTypeChild:
		sr.csr.parent.sr.SetAutomaticClose()
	}
	runtime.SetFinalizer(sr, func(r *StreamReader[T]) { r.Close() })
}

// transferAutomaticClose relinquishes the wrapper finalizer when merge extracts
// its underlying streams. The merged wrapper becomes the owner.
func (sr *StreamReader[T]) transferAutomaticClose() bool {
	if !sr.automaticClose {
		return false
	}
	runtime.SetFinalizer(sr, nil)
	return true
}
