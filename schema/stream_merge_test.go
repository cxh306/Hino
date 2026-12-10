package schema

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func mergeTestPipe[T any](
	values ...T,
) *StreamReader[T] {
	sr, sw := Pipe[T](len(values))

	for _, value := range values {
		sw.Send(value, nil)
	}

	sw.Close()
	return sr
}

func collectMerged[T any](
	t *testing.T,
	sr *StreamReader[T],
) []T {
	t.Helper()
	defer sr.Close()

	var result []T

	for {
		value, err := sr.Recv()

		if err == io.EOF {
			return result
		}

		if err != nil {
			t.Fatal(err)
		}

		result = append(result, value)
	}
}

func assertMergeValues(
	t *testing.T,
	got, want []int,
) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// ============================
// Input boundaries
// ============================

func TestMergeIdentity(t *testing.T) {
	if MergeStreamReaders[int](nil) != nil {
		t.Fatal("expected nil")
	}

	sr := StreamReaderFromArray([]int{1})
	defer sr.Close()

	merged := MergeStreamReaders(
		[]*StreamReader[int]{sr},
	)

	if merged != sr {
		t.Fatal("single reader must be reused")
	}
}

func TestMergeArrays(t *testing.T) {
	a := StreamReaderFromArray([]int{1, 2})
	b := StreamReaderFromArray([]int{3, 4})

	merged := MergeStreamReaders(
		[]*StreamReader[int]{a, b},
	)

	if merged.typ != readerTypeArray {
		t.Fatal("expected optimized array reader")
	}

	got := collectMerged(t, merged)

	assertMergeValues(t, got, []int{1, 2, 3, 4})
}

func TestMergeRemainingArray(t *testing.T) {
	a := StreamReaderFromArray([]int{1, 2, 3})
	b := StreamReaderFromArray([]int{4, 5})

	value, err := a.Recv()
	if value != 1 || err != nil {
		t.Fatalf("got %d, %v", value, err)
	}

	merged := MergeStreamReaders(
		[]*StreamReader[int]{a, b},
	)

	got := collectMerged(t, merged)

	assertMergeValues(t, got, []int{2, 3, 4, 5})
}

// ============================
// Static and dynamic Select
// ============================

func TestMergeAllSelectPaths(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 6, 10} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			readers := make([]*StreamReader[int], n)
			want := make([]int, n)

			for i := range readers {
				readers[i] = mergeTestPipe(i)
				want[i] = i
			}

			merged := MergeStreamReaders(readers)
			got := collectMerged(t, merged)

			sort.Ints(got)

			assertMergeValues(t, got, want)
		})
	}
}

func TestMergePreservesSourceOrder(t *testing.T) {
	a := mergeTestPipe(1, 2, 3)
	b := mergeTestPipe(4, 5, 6)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{a, b},
	)

	got := collectMerged(t, merged)

	var left, right []int

	for _, value := range got {
		if value <= 3 {
			left = append(left, value)
		} else {
			right = append(right, value)
		}
	}

	assertMergeValues(t, left, []int{1, 2, 3})
	assertMergeValues(t, right, []int{4, 5, 6})
}

func TestMergeSelectPathTransition(t *testing.T) {
	readers := make([]*StreamReader[int], 7)

	for i := range readers {
		// 所有输入均为空且已经关闭。
		readers[i] = mergeTestPipe[int]()
	}

	merged := MergeNamedStreamReaders(
		map[string]*StreamReader[int]{
			"a": readers[0],
			"b": readers[1],
			"c": readers[2],
			"d": readers[3],
			"e": readers[4],
			"f": readers[5],
			"g": readers[6],
		},
	)

	defer merged.Close()

	seen := make(map[string]bool)

	for i := 0; i < 7; i++ {
		_, err := merged.Recv()

		name, ok := GetSourceName(err)

		if !ok || seen[name] {
			t.Fatalf("unexpected SourceEOF: %v", err)
		}

		seen[name] = true

		want := 6 - i

		if len(merged.msr.nonClosed) != want {
			t.Fatal("incorrect active source count")
		}
	}

	if _, err := merged.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestMergeDoesNotWaitForSlowSource(t *testing.T) {
	slow, slowWriter := Pipe[int](0)
	fast := mergeTestPipe(42)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{slow, fast},
	)

	type result struct {
		value int
		err   error
	}

	done := make(chan result, 1)

	go func() {
		value, err := merged.Recv()
		done <- result{value, err}
	}()

	select {
	case got := <-done:
		slowWriter.Close()
		merged.Close()

		if got.value != 42 || got.err != nil {
			t.Fatalf("got %+v", got)
		}

	case <-time.After(2 * time.Second):
		// 先解除可能的上游阻塞，再清理。
		slowWriter.Close()
		<-done
		merged.Close()

		t.Fatal("ready source was blocked by slow source")
	}
}

// ============================
// Reader normalization
// ============================

func TestMergeMixedReaderTypes(t *testing.T) {
	a := StreamReaderFromArray([]int{1, 2})

	b := StreamReaderWithConvert(
		StreamReaderFromArray([]int{3, 4}),
		func(v int) (int, error) {
			return v * 10, nil
		},
	)

	copies := mergeTestPipe(5, 6).Copy(2)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{a, b, copies[0]},
	)

	got := collectMerged(t, merged)
	sort.Ints(got)

	assertMergeValues(
		t, got, []int{1, 2, 5, 6, 30, 40},
	)

	remaining := collectMerged(t, copies[1])

	assertMergeValues(t, remaining, []int{5, 6})
}

func TestMergeNestedFlatten(t *testing.T) {
	inner := MergeStreamReaders(
		[]*StreamReader[int]{
			mergeTestPipe(1),
			mergeTestPipe(2),
		},
	)

	outer := MergeStreamReaders(
		[]*StreamReader[int]{
			inner,
			mergeTestPipe(3),
		},
	)

	if len(outer.msr.sts) != 3 {
		t.Fatal("nested merge was not flattened")
	}

	got := collectMerged(t, outer)
	sort.Ints(got)

	assertMergeValues(t, got, []int{1, 2, 3})
}

func TestMergeCopy(t *testing.T) {
	merged := MergeStreamReaders(
		[]*StreamReader[int]{
			mergeTestPipe(1, 2),
			mergeTestPipe(3, 4),
		},
	)

	copies := merged.Copy(2)

	a := collectMerged(t, copies[0])
	b := collectMerged(t, copies[1])

	// 两个副本不仅数据相同，
	// 而且交错后的输出顺序也相同。
	assertMergeValues(t, a, b)

	sort.Ints(a)
	assertMergeValues(t, a, []int{1, 2, 3, 4})
}

// ============================
// Error and EOF
// ============================

func TestMergeErrorPropagation(t *testing.T) {
	a, aw := Pipe[int](2)
	expected := errors.New("upstream error")

	aw.Send(0, expected)
	aw.Send(10, nil)
	aw.Close()

	merged := MergeStreamReaders(
		[]*StreamReader[int]{
			a,
			mergeTestPipe(20),
		},
	)

	defer merged.Close()

	var values []int
	errorCount := 0

	for {
		value, err := merged.Recv()

		if err == io.EOF {
			break
		}

		if errors.Is(err, expected) {
			errorCount++
			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		values = append(values, value)
	}

	sort.Ints(values)

	assertMergeValues(t, values, []int{10, 20})

	if errorCount != 1 {
		t.Fatalf("error count = %d", errorCount)
	}
}

func TestMergeRepeatedEOF(t *testing.T) {
	merged := MergeStreamReaders(
		[]*StreamReader[int]{
			mergeTestPipe[int](),
			mergeTestPipe[int](),
		},
	)

	defer merged.Close()

	for i := 0; i < 3; i++ {
		if _, err := merged.Recv(); err != io.EOF {
			t.Fatalf("want EOF, got %v", err)
		}
	}
}

// ============================
// Named Merge
// ============================

func TestMergeNamedSingleReader(t *testing.T) {
	merged := MergeNamedStreamReaders(
		map[string]*StreamReader[int]{
			"agent": StreamReaderFromArray([]int{1}),
		},
	)

	defer merged.Close()

	value, err := merged.Recv()
	if value != 1 || err != nil {
		t.Fatalf("got %d, %v", value, err)
	}

	_, err = merged.Recv()

	name, ok := GetSourceName(err)

	if !ok || name != "agent" {
		t.Fatalf("unexpected SourceEOF: %v", err)
	}

	if _, err := merged.Recv(); err != io.EOF {
		t.Fatalf("want global EOF, got %v", err)
	}
}

func TestMergeNamedSourceBoundaries(t *testing.T) {
	merged := MergeNamedStreamReaders(
		map[string]*StreamReader[int]{
			"a": StreamReaderFromArray([]int{1, 2}),
			"b": StreamReaderFromArray([]int{3, 4}),
		},
	)

	defer merged.Close()

	counts := map[string]int{}
	ended := map[string]bool{}

	for {
		value, err := merged.Recv()

		if err == io.EOF {
			break
		}

		if name, ok := GetSourceName(err); ok {
			if ended[name] {
				t.Fatalf("duplicate EOF: %s", name)
			}

			if counts[name] != 2 {
				t.Fatalf("premature EOF: %s", name)
			}

			ended[name] = true
			continue
		}

		if err != nil {
			t.Fatal(err)
		}

		name := "a"
		if value >= 3 {
			name = "b"
		}

		if ended[name] {
			t.Fatal("data arrived after source EOF")
		}

		counts[name]++
	}

	if !ended["a"] || !ended["b"] {
		t.Fatal("missing source EOF")
	}
}

func TestMergeNamedNested(t *testing.T) {
	inner := MergeStreamReaders(
		[]*StreamReader[int]{
			mergeTestPipe(1),
			mergeTestPipe(2),
		},
	)

	outer := MergeNamedStreamReaders(
		map[string]*StreamReader[int]{
			"group": inner,
		},
	)

	defer outer.Close()

	var values []int

	for {
		value, err := outer.Recv()

		if name, ok := GetSourceName(err); ok {
			if name != "group" || len(values) != 2 {
				t.Fatal("incorrect group boundary")
			}
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		values = append(values, value)
	}

	if _, err := outer.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestMergeGetSourceName(t *testing.T) {
	err := fmt.Errorf(
		"wrapped: %w",
		&SourceEOF{sourceName: "agent"},
	)

	name, ok := GetSourceName(err)

	if !ok || name != "agent" {
		t.Fatalf("unexpected name: %s", name)
	}

	if errors.Is(err, io.EOF) {
		t.Fatal("SourceEOF is not global EOF")
	}

	if _, ok := GetSourceName(io.EOF); ok {
		t.Fatal("global EOF must not have a source")
	}
}

// ============================
// Bridge lifecycle
// ============================

func TestMergeBridgePanic(t *testing.T) {
	converted := StreamReaderWithConvert(
		StreamReaderFromArray([]int{1}),
		func(v int) (int, error) {
			panic("conversion panic")
		},
	)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{
			converted,
			mergeTestPipe[int](),
		},
	)

	defer merged.Close()

	_, err := merged.Recv()

	var panicErr *streamBridgePanicError

	if !errors.As(err, &panicErr) {
		t.Fatalf("expected panic error, got %v", err)
	}

	if !strings.Contains(err.Error(), "conversion panic") {
		t.Fatal("missing panic information")
	}

	if len(panicErr.stack) == 0 {
		t.Fatal("missing stack trace")
	}

	if _, err := merged.Recv(); err != io.EOF {
		t.Fatalf("want EOF, got %v", err)
	}
}

func TestMergeClosePropagation(t *testing.T) {
	a, aw := Pipe[int](0)
	b, bw := Pipe[int](0)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{a, b},
	)

	merged.Close()

	if !aw.Send(1, nil) {
		t.Fatal("source A still open")
	}

	if !bw.Send(2, nil) {
		t.Fatal("source B still open")
	}

	aw.Close()
	bw.Close()
}

func TestMergeBridgeClosePropagation(t *testing.T) {
	source, writer := Pipe[int](0)

	converted := StreamReaderWithConvert(
		source,
		func(v int) (int, error) {
			return v, nil
		},
	)

	merged := MergeStreamReaders(
		[]*StreamReader[int]{
			converted,
			mergeTestPipe[int](),
		},
	)

	producerDone := make(chan struct{})

	go func() {
		defer close(producerDone)
		defer writer.Close()

		for i := 0; ; i++ {
			if writer.Send(i, nil) {
				return
			}
		}
	}()

	_, err := merged.Recv()
	if err != nil {
		t.Fatal(err)
	}

	merged.Close()

	select {
	case <-producerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("bridge did not release producer")
	}
}
