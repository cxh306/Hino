package schema

import (
	"io"
	"testing"
)

func TestArrayReaderNormalFlow(t *testing.T) {
	sr := StreamReaderFromArray(
		[]int{10, 20, 30},
	)
	defer sr.Close()

	for _, expected := range []int{10, 20, 30} {
		value, err := sr.Recv()

		if err != nil || value != expected {
			t.Fatalf(
				"got (%d, %v), want (%d, nil)",
				value, err, expected,
			)
		}
	}

	value, err := sr.Recv()

	if err != io.EOF || value != 0 {
		t.Fatalf(
			"got (%d, %v), want EOF",
			value, err,
		)
	}
}

func TestArrayReaderEmpty(t *testing.T) {
	cases := []struct {
		name string
		arr  []int
	}{
		{"nil slice", nil},
		{"empty slice", []int{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sr := StreamReaderFromArray(tc.arr)
			defer sr.Close()

			value, err := sr.Recv()

			if value != 0 || err != io.EOF {
				t.Fatalf(
					"got (%d, %v), want EOF",
					value, err,
				)
			}
		})
	}
}

func TestArrayReaderZeroValue(t *testing.T) {
	sr := StreamReaderFromArray(
		[]int{0, 1, 0},
	)
	defer sr.Close()

	for _, expected := range []int{0, 1, 0} {
		value, err := sr.Recv()

		if err != nil || value != expected {
			t.Fatalf(
				"got (%d, %v), want %d",
				value, err, expected,
			)
		}
	}
}

func TestArrayReaderRepeatedEOF(t *testing.T) {
	sr := StreamReaderFromArray([]int{1})
	defer sr.Close()

	value, err := sr.Recv()

	if value != 1 || err != nil {
		t.Fatalf("got (%d, %v)", value, err)
	}

	for i := 0; i < 3; i++ {
		value, err = sr.Recv()

		if value != 0 || err != io.EOF {
			t.Fatalf(
				"got (%d, %v), want EOF",
				value, err,
			)
		}

		if sr.ar.index != 1 {
			t.Fatal("index advanced after EOF")
		}
	}
}

func TestArrayReaderSharedStorage(t *testing.T) {
	values := []int{10, 20}

	sr := StreamReaderFromArray(values)
	defer sr.Close()

	// 顺序修改，不涉及并发数据竞争。
	values[0] = 99

	value, err := sr.Recv()

	if value != 99 || err != nil {
		t.Fatalf(
			"got (%d, %v), want 99",
			value, err,
		)
	}
}

func TestArrayReaderIndependentInstances(t *testing.T) {
	values := []int{1, 2, 3}

	a := StreamReaderFromArray(values)
	b := StreamReaderFromArray(values)

	defer a.Close()
	defer b.Close()

	for _, expected := range []int{1, 2} {
		value, err := a.Recv()

		if value != expected || err != nil {
			t.Fatalf("reader A: %d, %v", value, err)
		}
	}

	value, err := b.Recv()

	if value != 1 || err != nil {
		t.Fatalf("reader B: %d, %v", value, err)
	}
}

func TestReaderUnifiedAPI(t *testing.T) {
	channelReader, writer := Pipe[int](1)

	writer.Send(42, nil)
	writer.Close()

	arrayReader := StreamReaderFromArray(
		[]int{42},
	)

	readers := []*StreamReader[int]{
		channelReader,
		arrayReader,
	}

	// 消费者不需要知道底层 Reader 类型。
	for _, reader := range readers {
		func() {
			defer reader.Close()

			value, err := reader.Recv()

			if value != 42 || err != nil {
				t.Fatalf("got (%d, %v)", value, err)
			}

			_, err = reader.Recv()

			if err != io.EOF {
				t.Fatalf("want EOF, got %v", err)
			}
		}()
	}
}
