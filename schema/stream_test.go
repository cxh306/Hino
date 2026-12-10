package schema

import (
	"errors"
	"io"
	"testing"
	"time"
)

func TestPipeNormalFlow(t *testing.T) {
	sr, sw := Pipe[int](2)
	defer sr.Close()

	if sw.Send(10, nil) {
		t.Fatal("reader unexpectedly closed")
	}

	if sw.Send(20, nil) {
		t.Fatal("reader unexpectedly closed")
	}

	sw.Close()

	value, err := sr.Recv()
	if value != 10 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}

	value, err = sr.Recv()
	if value != 20 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}

	_, err = sr.Recv()
	if err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestPipeZeroValue(t *testing.T) {
	sr, sw := Pipe[int](1)
	defer sr.Close()

	sw.Send(0, nil)
	sw.Close()

	value, err := sr.Recv()

	if value != 0 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}

	_, err = sr.Recv()

	if err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestPipeErrorPropagation(t *testing.T) {
	sr, sw := Pipe[int](2)
	defer sr.Close()

	expected := errors.New("upstream error")

	sw.Send(0, expected)
	sw.Send(100, nil)
	sw.Close()

	_, err := sr.Recv()

	if !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}

	value, err := sr.Recv()

	if value != 100 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}
}

func TestPipeReaderClose(t *testing.T) {
	sr, sw := Pipe[int](1)
	defer sw.Close()

	sr.Close()

	if !sw.Send(1, nil) {
		t.Fatal("expected closed signal")
	}

	if len(sw.stm.items) != 0 {
		t.Fatal("data sent after reader closed")
	}
}

func TestPipeUnblockWriter(t *testing.T) {
	sr, sw := Pipe[int](0)

	started := make(chan struct{})
	done := make(chan bool, 1)

	go func() {
		defer sw.Close()

		close(started)

		done <- sw.Send(1, nil)
	}()

	<-started

	sr.Close()

	select {
	case closed := <-done:
		if !closed {
			t.Fatal("expected closed signal")
		}

	case <-time.After(time.Second):
		t.Fatal("writer did not exit")
	}
}

func TestPipeConcurrentFlow(t *testing.T) {
	sr, sw := Pipe[int](2)

	defer sr.Close()

	go func() {
		defer sw.Close()

		for i := 0; i < 100; i++ {
			if sw.Send(i, nil) {
				return
			}
		}
	}()

	for i := 0; i < 100; i++ {
		value, err := sr.Recv()

		if err != nil {
			t.Fatal(err)
		}

		if value != i {
			t.Fatalf("got %d, want %d", value, i)
		}
	}

	_, err := sr.Recv()

	if err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}
