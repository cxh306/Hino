package schema

import (
	"io"
	"sync"
	"sync/atomic"
)

// cpStreamElement represents a lazily initialized
// element in the shared stream cache.
type cpStreamElement[T any] struct {
	once sync.Once

	next *cpStreamElement[T]

	item streamItem[T]
}

// parentStreamReader owns the upstream reader and
// manages the read positions of all children.
type parentStreamReader[T any] struct {
	sr *StreamReader[T]

	subStreamList []*cpStreamElement[T]

	closedNum uint32
}

// childStreamReader represents one independent consumer.
type childStreamReader[T any] struct {
	parent *parentStreamReader[T]

	index int
}

// ============================
// Constructor
// ============================

func copyStreamReaders[T any](
	sr *StreamReader[T],
	n int,
) []*StreamReader[T] {
	parent := &parentStreamReader[T]{
		sr: sr,
		subStreamList: make(
			[]*cpStreamElement[T], n,
		),
	}

	elem := &cpStreamElement[T]{}

	for i := range parent.subStreamList {
		parent.subStreamList[i] = elem
	}

	result := make([]*StreamReader[T], n)

	for i := range result {
		result[i] = &StreamReader[T]{
			typ: readerTypeChild,
			csr: &childStreamReader[T]{
				parent: parent,
				index:  i,
			},
		}
	}

	return result
}

// ============================
// Child Reader
// ============================

func (csr *childStreamReader[T]) recv() (T, error) {
	return csr.parent.peek(csr.index)
}

func (csr *childStreamReader[T]) close() {
	csr.parent.close(csr.index)
}

// ============================
// Parent Reader
// ============================

func (p *parentStreamReader[T]) peek(
	idx int,
) (chunk T, err error) {
	elem := p.subStreamList[idx]

	if elem == nil {
		return chunk, ErrRecvAfterClosed
	}

	elem.once.Do(func() {
		chunk, err = p.sr.Recv()

		elem.item = streamItem[T]{
			chunk: chunk,
			err:   err,
		}

		if err != io.EOF {
			elem.next = &cpStreamElement[T]{}

			p.subStreamList[idx] = elem.next
		}
	})

	chunk = elem.item.chunk
	err = elem.item.err

	if err != io.EOF {
		p.subStreamList[idx] = elem.next
	}

	return chunk, err
}

func (p *parentStreamReader[T]) close(idx int) {
	if p.subStreamList[idx] == nil {
		return
	}

	p.subStreamList[idx] = nil

	count := atomic.AddUint32(
		&p.closedNum, 1,
	)

	if int(count) == len(p.subStreamList) {
		p.sr.Close()
	}
}

func (csr *childStreamReader[T]) toStream() *stream[T] {
	return toStream[T](csr)
}
