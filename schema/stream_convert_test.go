package schema

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"testing"
)

func requireConvertValues[T comparable](
	t *testing.T,
	sr *StreamReader[T],
	expected []T,
) {
	t.Helper()

	for _, want := range expected {
		got, err := sr.Recv()

		if err != nil || got != want {
			t.Fatalf(
				"got (%v, %v), want (%v, nil)",
				got, err, want,
			)
		}
	}

	if _, err := sr.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestConvertTypeAdaptation(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2, 3},
	)

	target := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			return strconv.Itoa(v), nil
		},
	)

	defer target.Close()

	requireConvertValues(
		t, target, []string{"1", "2", "3"},
	)
}

func TestConvertLazyEvaluation(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2},
	)

	calls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			calls++
			return v * 10, nil
		},
	)

	defer target.Close()

	if calls != 0 || source.ar.index != 0 {
		t.Fatal("constructor eagerly consumed data")
	}

	value, err := target.Recv()

	if value != 10 || err != nil {
		t.Fatalf("got %d, %v", value, err)
	}

	if calls != 1 || source.ar.index != 1 {
		t.Fatal("unexpected source read count")
	}
}

func TestConvertFilter(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{0, 1, 0, 2, 0},
	)

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			if v == 0 {
				return 0, fmt.Errorf(
					"filtered: %w", ErrNoValue,
				)
			}

			return v * 10, nil
		},
	)

	defer target.Close()

	requireConvertValues(
		t, target, []int{10, 20},
	)
}

func TestConvertFilterAll(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2, 3},
	)

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return 0, ErrNoValue
		},
	)

	defer target.Close()

	if _, err := target.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestConvertValidZeroValue(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1},
	)

	target := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			return "", nil
		},
	)

	defer target.Close()

	requireConvertValues(
		t, target, []string{""},
	)
}

func TestConvertUpstreamErrorWrapper(t *testing.T) {
	source, writer := Pipe[int](2)

	expected := errors.New("upstream error")

	writer.Send(0, expected)
	writer.Send(42, nil)
	writer.Close()

	calls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			calls++
			return v, nil
		},
		WithErrWrapper(func(err error) error {
			return fmt.Errorf("wrapped: %w", err)
		}),
	)

	defer target.Close()

	value, err := target.Recv()

	if value != 0 ||
		!errors.Is(err, expected) ||
		err.Error() != "wrapped: upstream error" {
		t.Fatalf("unexpected result: %d, %v", value, err)
	}

	if calls != 0 {
		t.Fatal("errored chunk was converted")
	}

	requireConvertValues(
		t, target, []int{42},
	)
}

func TestConvertSkipUpstreamError(t *testing.T) {
	source, writer := Pipe[int](3)

	writer.Send(1, nil)
	writer.Send(0, errors.New("skip me"))
	writer.Send(2, nil)
	writer.Close()

	wrapperCalls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v * 10, nil
		},
		WithErrWrapper(func(err error) error {
			wrapperCalls++
			return nil
		}),
	)

	defer target.Close()

	requireConvertValues(
		t, target, []int{10, 20},
	)

	if wrapperCalls != 1 {
		t.Fatalf("wrapper calls = %d", wrapperCalls)
	}
}

func TestConvertUpstreamSentinelNotFiltered(
	t *testing.T,
) {
	source, writer := Pipe[int](1)

	writer.Send(0, ErrNoValue)
	writer.Close()

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v, nil
		},
	)

	defer target.Close()

	if _, err := target.Recv(); !errors.Is(err, ErrNoValue) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConvertFunctionErrorNotWrapped(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2},
	)

	expected := errors.New("conversion failed")

	wrapperCalls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			if v == 1 {
				return 99, expected
			}

			return v, nil
		},
		WithErrWrapper(func(err error) error {
			wrapperCalls++
			return nil
		}),
	)

	defer target.Close()

	value, err := target.Recv()

	if value != 99 || !errors.Is(err, expected) {
		t.Fatalf("unexpected result: %d, %v", value, err)
	}

	if wrapperCalls != 0 {
		t.Fatal("conversion error was wrapped")
	}

	requireConvertValues(
		t, target, []int{2},
	)
}

func TestConvertOnEOFValue(t *testing.T) {
	source := StreamReaderFromArray([]int{1})

	eofCalls := 0
	convertCalls := 0
	wrapperCalls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			convertCalls++
			return strconv.Itoa(v), nil
		},
		WithOnEOF(func() (any, error) {
			eofCalls++
			return "END", nil
		}),
		WithErrWrapper(func(err error) error {
			wrapperCalls++
			return err
		}),
	)

	defer target.Close()

	requireConvertValues(
		t, target, []string{"1", "END"},
	)

	// EOF 回调不能重复执行。
	if _, err := target.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}

	if eofCalls != 1 {
		t.Fatalf("EOF calls = %d", eofCalls)
	}

	// EOF 注入的值不能再次经过 convert。
	if convertCalls != 1 {
		t.Fatalf("convert calls = %d", convertCalls)
	}

	// EOF 不能进入普通错误包装器。
	if wrapperCalls != 0 {
		t.Fatalf("wrapper calls = %d", wrapperCalls)
	}
}

func TestConvertOnEOFError(t *testing.T) {
	source := StreamReaderFromArray([]int{})

	expected := errors.New("incomplete result")

	calls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v, nil
		},
		WithOnEOF(func() (any, error) {
			calls++
			return nil, expected
		}),
	)

	defer target.Close()

	if _, err := target.Recv(); !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := target.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}

	if calls != 1 {
		t.Fatalf("EOF calls = %d", calls)
	}
}

func TestConvertOnEOFPassThrough(t *testing.T) {
	source := StreamReaderFromArray([]int{})

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v, nil
		},
		WithOnEOF(func() (any, error) {
			return nil, io.EOF
		}),
	)

	defer target.Close()

	if _, err := target.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestConvertOnEOFNilValue(t *testing.T) {
	source := StreamReaderFromArray([]int{})

	target := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			return strconv.Itoa(v), nil
		},
		WithOnEOF(func() (any, error) {
			return nil, nil
		}),
	)

	defer target.Close()

	// nil, nil 在这里会产生目标类型的零值。
	requireConvertValues(
		t, target, []string{""},
	)
}

func TestConvertCloseDoesNotInvokeOnEOF(t *testing.T) {
	source, writer := Pipe[int](1)

	calls := 0

	target := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v, nil
		},
		WithOnEOF(func() (any, error) {
			calls++
			return nil, io.EOF
		}),
	)

	target.Close()

	if calls != 0 {
		t.Fatal("Close unexpectedly invoked OnEOF")
	}

	if !writer.Send(1, nil) {
		t.Fatal("upstream reader was not closed")
	}

	writer.Close()
}

func TestConvertChained(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{10, 20},
	)

	first := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			return strconv.Itoa(v), nil
		},
	)

	second := StreamReaderWithConvert(
		first,
		func(v string) ([]byte, error) {
			return []byte(v), nil
		},
	)

	defer second.Close()

	for _, want := range [][]byte{
		[]byte("10"),
		[]byte("20"),
	} {
		got, err := second.Recv()

		if err != nil ||
			!reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, %v", got, err)
		}
	}

	if _, err := second.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestConvertThenCopy(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2, 3},
	)

	calls := 0

	converted := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			calls++
			return v * 10, nil
		},
	)

	copies := converted.Copy(2)

	for _, child := range copies {
		requireConvertValues(
			t, child, []int{10, 20, 30},
		)
		child.Close()
	}

	// 转换结果被共享，每个元素只转换一次。
	if calls != 3 {
		t.Fatalf("convert calls = %d", calls)
	}
}

func TestCopyThenConvert(t *testing.T) {
	source := StreamReaderFromArray(
		[]int{1, 2, 3},
	)

	copies := source.Copy(2)

	calls := 0

	for _, child := range copies {
		converted := StreamReaderWithConvert(
			child,
			func(v int) (int, error) {
				calls++
				return v * 10, nil
			},
		)

		requireConvertValues(
			t, converted, []int{10, 20, 30},
		)

		converted.Close()
	}

	// 每个分支独立转换。
	if calls != 6 {
		t.Fatalf("convert calls = %d", calls)
	}
}

func TestConvertNestedClosePropagation(t *testing.T) {
	source, writer := Pipe[int](1)

	first := StreamReaderWithConvert(
		source,
		func(v int) (string, error) {
			return strconv.Itoa(v), nil
		},
	)

	second := StreamReaderWithConvert(
		first,
		func(v string) ([]byte, error) {
			return []byte(v), nil
		},
	)

	second.Close()

	if !writer.Send(1, nil) {
		t.Fatal("close did not reach source")
	}

	writer.Close()
}
