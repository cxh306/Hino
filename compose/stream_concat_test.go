package compose

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"hino/schema"
)

type concatTestChunk struct {
	Text  string
	Count int
}

type concatFailureChunk struct {
	Value int
}

type concatUnknownChunk struct {
	Value string
}

var errTestConcat = errors.New("concat failed")

func init() {
	RegisterStreamChunkConcatFunc(
		func(items []concatTestChunk) (
			concatTestChunk, error,
		) {
			var result concatTestChunk

			for _, item := range items {
				result.Text += item.Text
				result.Count += item.Count
			}

			return result, nil
		},
	)

	RegisterStreamChunkConcatFunc(
		func(items []concatFailureChunk) (
			concatFailureChunk, error,
		) {
			return concatFailureChunk{
				Value: 100,
			}, errTestConcat
		},
	)
}

func assertConcatReaderClosed[T any](
	t *testing.T,
	sw *schema.StreamWriter[T],
) {
	t.Helper()

	select {
	case <-sw.Done():
	default:
		t.Fatal("stream reader was not closed")
	}
}

func TestStreamConcatString(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]string{"Hello", " ", "World"},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got != "Hello World" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestStreamConcatInt(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]int{1, 2, 3},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got != 3 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestStreamConcatEmpty(t *testing.T) {
	sr, sw := schema.Pipe[string](0)
	sw.Close()

	got, err := concatStreamReader(sr)

	if got != "" ||
		!errors.Is(err, emptyStreamConcatErr) {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatSingle(t *testing.T) {
	original := &schema.Message{
		Role:    schema.Assistant,
		Content: "hello",
	}

	sr := schema.StreamReaderFromArray(
		[]*schema.Message{original},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got != original {
		t.Fatal("single chunk identity was not preserved")
	}
}

func TestStreamConcatSingleZeroValue(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]int{0},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestStreamConcatSingleBypassesRegistry(t *testing.T) {
	// This type has a registered function that always
	// returns an error. A single chunk must bypass it.
	original := concatFailureChunk{Value: 10}

	sr := schema.StreamReaderFromArray(
		[]concatFailureChunk{original},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got != original {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatCustomType(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]concatTestChunk{
			{Text: "A", Count: 1},
			{Text: "B", Count: 2},
			{Text: "C", Count: 3},
		},
	)

	got, err := concatStreamReader(sr)

	want := concatTestChunk{
		Text:  "ABC",
		Count: 6,
	}

	if err != nil || got != want {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatUnknownType(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]concatUnknownChunk{
			{},
			{Value: "hello"},
			{},
		},
	)

	got, err := concatStreamReader(sr)

	if err != nil || got.Value != "hello" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatUnknownConflict(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]concatUnknownChunk{
			{Value: "A"},
			{Value: "B"},
		},
	)

	got, err := concatStreamReader(sr)

	if err == nil ||
		got != (concatUnknownChunk{}) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatRegistryError(t *testing.T) {
	sr, sw := schema.Pipe[concatFailureChunk](2)

	sw.Send(concatFailureChunk{Value: 1}, nil)
	sw.Send(concatFailureChunk{Value: 2}, nil)
	sw.Close()

	got, err := concatStreamReader(sr)

	if !errors.Is(err, errTestConcat) ||
		got != (concatFailureChunk{}) {
		t.Fatalf("got %+v, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatMessage(t *testing.T) {
	index := 0

	sr := schema.StreamReaderFromArray(
		[]*schema.Message{
			{
				Role:    schema.Assistant,
				Content: "Searching",
				ToolCalls: []schema.ToolCall{
					{
						Index: &index,
						ID:    "call_1",
						Type:  "function",
						Function: schema.FunctionCall{
							Name:      "search",
							Arguments: `{"query":`,
						},
					},
				},
			},
			{
				Content: "...",
				ToolCalls: []schema.ToolCall{
					{
						Index: &index,
						Function: schema.FunctionCall{
							Arguments: `"Go"}`,
						},
					},
				},
			},
		},
	)

	got, err := concatStreamReader(sr)

	if err != nil {
		t.Fatal(err)
	}

	if got.Role != schema.Assistant ||
		got.Content != "Searching..." ||
		len(got.ToolCalls) != 1 {
		t.Fatalf("got %+v", got)
	}

	call := got.ToolCalls[0]

	if call.ID != "call_1" ||
		call.Function.Name != "search" ||
		call.Function.Arguments != `{"query":"Go"}` {
		t.Fatalf("got %+v", call)
	}
}

func TestStreamConcatMessageArray(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[][]*schema.Message{
			{
				{Content: "A"},
				nil,
			},
			{
				{Content: "B"},
				{Content: "X"},
			},
			{
				nil,
				{Content: "Y"},
			},
		},
	)

	got, err := concatStreamReader(sr)

	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 2 ||
		got[0] == nil ||
		got[1] == nil ||
		got[0].Content != "AB" ||
		got[1].Content != "XY" {
		t.Fatalf("got %+v", got)
	}
}

func TestStreamConcatMap(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]map[string]any{
			{
				"text": "Hello",
				"nested": map[string]any{
					"value": "A",
				},
				"custom": concatTestChunk{
					Count: 1,
				},
			},
			{
				"text": " World",
				"nested": map[string]any{
					"value": "B",
				},
				"custom": concatTestChunk{
					Count: 2,
				},
			},
		},
	)

	got, err := concatStreamReader(sr)

	want := map[string]any{
		"text": "Hello World",
		"nested": map[string]any{
			"value": "AB",
		},
		"custom": concatTestChunk{
			Count: 3,
		},
	}

	if err != nil ||
		!reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatMapConflict(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]map[string]any{
			{"value": "hello"},
			{"value": 123},
		},
	)

	got, err := concatStreamReader(sr)

	if err == nil || got != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestStreamConcatReadError(t *testing.T) {
	expected := errors.New("upstream failed")

	sr, sw := schema.Pipe[string](3)

	sw.Send("Hello", nil)
	sw.Send("", expected)
	sw.Send("World", nil)
	sw.Close()

	got, err := concatStreamReader(sr)

	if got != "" ||
		!errors.Is(err, expected) ||
		!strings.Contains(err.Error(), "failed to read") {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatIgnoredError(t *testing.T) {
	ignored := errors.New("stop collecting")

	sr, sw := schema.Pipe[string](4)

	sw.Send("Hello", nil)
	sw.Send(" World", nil)
	sw.Send("", ignored)
	sw.Send("unread", nil)
	sw.Close()

	filterCalls := 0

	got, err := concatStreamReaderWithErrorFilter(
		sr,
		func(err error) bool {
			filterCalls++
			return errors.Is(err, ignored)
		},
	)

	if err != nil ||
		got != "Hello World" ||
		filterCalls != 1 {
		t.Fatalf(
			"got %q, err=%v, calls=%d",
			got, err, filterCalls,
		)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatIgnoredErrorBeforeData(t *testing.T) {
	sr, sw := schema.Pipe[string](1)

	sw.Send("", errors.New("stop"))
	sw.Close()

	got, err := concatStreamReaderWithErrorFilter(
		sr,
		func(error) bool {
			return true
		},
	)

	if got != "" ||
		!errors.Is(err, emptyStreamConcatErr) {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatRejectedError(t *testing.T) {
	expected := errors.New("read failed")

	sr, sw := schema.Pipe[int](2)

	sw.Send(1, nil)
	sw.Send(0, expected)
	sw.Close()

	got, err := concatStreamReaderWithErrorFilter(
		sr,
		func(error) bool {
			return false
		},
	)

	if got != 0 || !errors.Is(err, expected) {
		t.Fatalf("got %v, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestStreamConcatNamedMerge(t *testing.T) {
	left := schema.StreamReaderFromArray(
		[]map[string]any{
			{"left": "A"},
			{"left": "B"},
		},
	)

	right := schema.StreamReaderFromArray(
		[]map[string]any{
			{"right": "X"},
			{"right": "Y"},
		},
	)

	merged := schema.MergeNamedStreamReaders(
		map[string]*schema.StreamReader[map[string]any]{
			"left":  left,
			"right": right,
		},
	)

	filterCalls := 0

	got, err := concatStreamReaderWithErrorFilter(
		merged,
		func(error) bool {
			filterCalls++
			return true
		},
	)

	want := map[string]any{
		"left":  "AB",
		"right": "XY",
	}

	if err != nil ||
		!reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}

	// Neither SourceEOF nor global EOF should
	// reach the custom error filter.
	if filterCalls != 0 {
		t.Fatal("EOF reached the error filter")
	}
}

func TestStreamConcatConcurrentProducer(t *testing.T) {
	sr, sw := schema.Pipe[string](0)

	go func() {
		defer sw.Close()

		for _, chunk := range []string{
			"A", "B", "C",
		} {
			if sw.Send(chunk, nil) {
				return
			}
		}
	}()

	got, err := concatStreamReader(sr)

	if err != nil || got != "ABC" {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, sw)
}

func TestDefaultImplConcatStreamReader(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]string{"A", "B"},
	)

	got, err := defaultImplConcatStreamReader(sr)

	if err != nil || got != "AB" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestDefaultImplConcatStreamReaderError(t *testing.T) {
	sr := schema.StreamReaderFromArray(
		[]string{},
	)

	got, err := defaultImplConcatStreamReader(sr)

	if got != "" ||
		!errors.Is(err, emptyStreamConcatErr) ||
		!strings.Contains(
			err.Error(),
			"concat stream reader fail",
		) {
		t.Fatalf("got %q, %v", got, err)
	}
}
