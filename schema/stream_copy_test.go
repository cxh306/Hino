package schema

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func requireCopyValues(
	t *testing.T,
	sr *StreamReader[int],
	expected []int,
) {
	t.Helper()

	for _, want := range expected {
		got, err := sr.Recv()

		if err != nil || got != want {
			t.Fatalf(
				"got (%d, %v), want (%d, nil)",
				got, err, want,
			)
		}
	}

	_, err := sr.Recv()

	if err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestCopyIdentity(t *testing.T) {
	sr := StreamReaderFromArray([]int{1})
	defer sr.Close()

	for _, n := range []int{0, 1} {
		copies := sr.Copy(n)

		if len(copies) != 1 || copies[0] != sr {
			t.Fatalf("unexpected Copy(%d) result", n)
		}
	}
}

func TestCopyArray(t *testing.T) {
	sr := StreamReaderFromArray(
		[]int{10, 20, 30},
	)

	copies := sr.Copy(3)

	for _, child := range copies {
		requireCopyValues(
			t, child, []int{10, 20, 30},
		)

		child.Close()
	}
}

func TestCopyLazyInitialization(t *testing.T) {
	sr, sw := Pipe[int](2)

	sw.Send(10, nil)
	sw.Send(20, nil)
	sw.Close()

	children := sr.Copy(2)

	defer children[0].Close()
	defer children[1].Close()

	// Copy 本身不应该消费上游。
	if len(sw.stm.items) != 2 {
		t.Fatal("Copy eagerly consumed upstream")
	}

	a := children[0]
	b := children[1]

	got, err := a.Recv()
	if got != 10 || err != nil {
		t.Fatalf("A got %d, %v", got, err)
	}

	if len(sw.stm.items) != 1 {
		t.Fatal("unexpected upstream read count")
	}

	got, err = b.Recv()
	if got != 10 || err != nil {
		t.Fatalf("B got %d, %v", got, err)
	}

	// B 应该复用已经缓存的数据。
	if len(sw.stm.items) != 1 {
		t.Fatal("B consumed upstream again")
	}
}

func TestCopyIndependentConsumers(t *testing.T) {
	sr, sw := Pipe[int](3)

	for _, value := range []int{10, 20, 30} {
		sw.Send(value, nil)
	}

	sw.Close()

	copies := sr.Copy(2)

	// A 完整读取后关闭。
	requireCopyValues(
		t, copies[0], []int{10, 20, 30},
	)
	copies[0].Close()

	// B 仍然可以获得完整数据。
	requireCopyValues(
		t, copies[1], []int{10, 20, 30},
	)
	copies[1].Close()
}

func TestCopyConcurrentReaders(t *testing.T) {
	const (
		count   = 1000
		readers = 16
	)

	sr, sw := Pipe[int](2)
	copies := sr.Copy(readers)

	producerDone := make(chan struct{})

	go func() {
		defer close(producerDone)
		defer sw.Close()

		for i := 0; i < count; i++ {
			if sw.Send(i, nil) {
				return
			}
		}
	}()

	var wg sync.WaitGroup

	for _, child := range copies {
		wg.Add(1)

		go func(r *StreamReader[int]) {
			defer wg.Done()
			defer r.Close()

			for i := 0; i < count; i++ {
				value, err := r.Recv()

				if err != nil || value != i {
					t.Errorf(
						"got (%d, %v), want %d",
						value, err, i,
					)
					return
				}
			}

			if _, err := r.Recv(); err != io.EOF {
				t.Errorf("want EOF, got %v", err)
			}
		}(child)
	}

	wg.Wait()
	<-producerDone

	parent := copies[0].csr.parent

	if got := atomic.LoadUint32(
		&parent.closedNum,
	); got != readers {
		t.Fatalf("closedNum = %d", got)
	}
}

func TestCopyErrorPropagation(t *testing.T) {
	sr, sw := Pipe[int](3)

	expected := errors.New("temporary error")

	sw.Send(10, nil)
	sw.Send(0, expected)
	sw.Send(30, nil)
	sw.Close()

	copies := sr.Copy(2)

	for _, child := range copies {
		value, err := child.Recv()

		if value != 10 || err != nil {
			t.Fatalf("first value: %d, %v", value, err)
		}

		_, err = child.Recv()

		if !errors.Is(err, expected) {
			t.Fatalf("unexpected error: %v", err)
		}

		value, err = child.Recv()

		if value != 30 || err != nil {
			t.Fatalf("last value: %d, %v", value, err)
		}

		if _, err := child.Recv(); err != io.EOF {
			t.Fatalf("want EOF, got %v", err)
		}

		child.Close()
	}
}

func TestCopyRepeatedEOF(t *testing.T) {
	sr, sw := Pipe[int](0)
	sw.Close()

	copies := sr.Copy(2)

	for _, child := range copies {
		for i := 0; i < 3; i++ {
			value, err := child.Recv()

			if value != 0 || err != io.EOF {
				t.Fatalf("got (%d, %v)", value, err)
			}
		}

		child.Close()
	}
}

func TestCopyClosePropagation(t *testing.T) {
	sr, sw := Pipe[int](1)
	copies := sr.Copy(2)

	copies[0].Close()

	// 第一个消费者关闭后，上游仍然可用。
	if sw.Send(42, nil) {
		t.Fatal("upstream closed too early")
	}

	value, err := copies[1].Recv()

	if value != 42 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}

	// 最后一个消费者关闭。
	copies[1].Close()

	if !sw.Send(43, nil) {
		t.Fatal("upstream was not closed")
	}

	sw.Close()
}

func TestCopyCloseUnblocksProducer(t *testing.T) {
	sr, sw := Pipe[int](0)
	copies := sr.Copy(3)

	done := make(chan bool, 1)

	go func() {
		defer sw.Close()

		done <- sw.Send(1, nil)
	}()

	// 并发关闭不同 Child。
	var wg sync.WaitGroup

	for _, child := range copies {
		wg.Add(1)

		go func(r *StreamReader[int]) {
			defer wg.Done()
			r.Close()
		}(child)
	}

	wg.Wait()

	select {
	case closed := <-done:
		if !closed {
			t.Fatal("expected close signal")
		}

	case <-time.After(2 * time.Second):
		t.Fatal("producer did not exit")
	}

	parent := copies[0].csr.parent

	if atomic.LoadUint32(&parent.closedNum) != 3 {
		t.Fatal("incorrect closed count")
	}
}

func TestCopySequentialDoubleClose(t *testing.T) {
	sr, sw := Pipe[int](0)
	copies := sr.Copy(2)

	copies[0].Close()
	copies[0].Close()

	parent := copies[0].csr.parent

	if atomic.LoadUint32(&parent.closedNum) != 1 {
		t.Fatal("child counted more than once")
	}

	copies[1].Close()
	sw.Close()
}

func TestCopyRecvAfterClosed(t *testing.T) {
	sr, sw := Pipe[int](0)
	copies := sr.Copy(2)

	copies[0].Close()

	_, err := copies[0].Recv()

	if !errors.Is(err, ErrRecvAfterClosed) {
		t.Fatalf("unexpected error: %v", err)
	}

	copies[1].Close()
	sw.Close()
}

func TestCopyNested(t *testing.T) {
	sr, sw := Pipe[int](3)

	sw.Send(1, nil)
	sw.Send(2, nil)
	sw.Send(3, nil)
	sw.Close()

	outer := sr.Copy(2)

	// 将第二个 Child 的所有权交给新的 Parent。
	inner := outer[1].Copy(2)

	requireCopyValues(
		t, outer[0], []int{1, 2, 3},
	)

	outer[0].Close()

	for _, child := range inner {
		requireCopyValues(
			t, child, []int{1, 2, 3},
		)

		child.Close()
	}

	// 内层全部关闭后，outer[1] 也应被关闭。
	parent := outer[0].csr.parent

	if atomic.LoadUint32(&parent.closedNum) != 2 {
		t.Fatal("nested close did not propagate")
	}
}

func TestCopyCursorLifecycle(t *testing.T) {
	sr, sw := Pipe[int](2)

	sw.Send(10, nil)
	sw.Send(20, nil)
	sw.Close()

	copies := sr.Copy(2)
	parent := copies[0].csr.parent

	head := parent.subStreamList[0]

	if head != parent.subStreamList[1] {
		t.Fatal("initial cursor not shared")
	}

	copies[0].Recv()

	if parent.subStreamList[0] == head {
		t.Fatal("A cursor did not advance")
	}

	if parent.subStreamList[1] != head {
		t.Fatal("B cursor changed unexpectedly")
	}

	copies[1].Recv()

	if parent.subStreamList[0] !=
		parent.subStreamList[1] {
		t.Fatal("children should share next element")
	}

	copies[0].Close()

	if parent.subStreamList[0] != nil {
		t.Fatal("A cursor not released")
	}

	copies[1].Close()

	if parent.subStreamList[1] != nil {
		t.Fatal("B cursor not released")
	}
}
