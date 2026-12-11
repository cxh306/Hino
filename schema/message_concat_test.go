package schema

import (
	"errors"
	"reflect"
	"testing"

	"hino/internal"
)

func TestConcatMessageContent(t *testing.T) {
	got, err := ConcatMessages([]*Message{
		{
			Role:             Assistant,
			Name:             "model",
			Content:          "Hello",
			ReasoningContent: "Think",
		},
		{
			Content:          " World",
			ReasoningContent: " More",
		},
		{
			Role: Assistant,
			Name: "model",
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if got.Role != Assistant ||
		got.Name != "model" ||
		got.Content != "Hello World" ||
		got.ReasoningContent != "Think More" {
		t.Fatalf("got %+v", got)
	}

	if got.ResponseMeta != nil {
		t.Fatal("unexpected response metadata")
	}
}

func TestConcatMessageIdentityConflict(t *testing.T) {
	cases := []struct {
		name string
		msgs []*Message
	}{
		{
			"role",
			[]*Message{
				{Role: User},
				{Role: Assistant},
			},
		},
		{
			"name",
			[]*Message{
				{Name: "A"},
				{Name: "B"},
			},
		},
		{
			"tool call id",
			[]*Message{
				{ToolCallID: "call_a"},
				{ToolCallID: "call_b"},
			},
		},
		{
			"tool name",
			[]*Message{
				{ToolName: "search"},
				{ToolName: "weather"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ConcatMessages(tc.msgs)

			if err == nil {
				t.Fatal("expected conflict")
			}
		})
	}
}

func TestConcatMessageIdentityLateArrival(t *testing.T) {
	got, err := ConcatMessages([]*Message{
		{Content: "A"},
		{
			Role:       Tool,
			Name:       "executor",
			ToolCallID: "call_1",
			ToolName:   "search",
			Content:    "B",
		},
		{Content: "C"},
	})

	if err != nil {
		t.Fatal(err)
	}

	if got.Role != Tool ||
		got.Name != "executor" ||
		got.ToolCallID != "call_1" ||
		got.ToolName != "search" ||
		got.Content != "ABC" {
		t.Fatalf("got %+v", got)
	}
}

func TestConcatMessageEmptyAndNil(t *testing.T) {
	got, err := ConcatMessages(nil)

	if err != nil ||
		!reflect.DeepEqual(got, &Message{}) {
		t.Fatalf("got %+v, %v", got, err)
	}

	_, err = ConcatMessages([]*Message{
		{Content: "A"},
		nil,
	})

	if err == nil {
		t.Fatal("expected nil chunk error")
	}
}

func TestConcatMessageResponseMeta(t *testing.T) {
	got, err := ConcatMessages([]*Message{
		{
			ResponseMeta: &ResponseMeta{
				FinishReason: "length",
				Usage: &TokenUsage{
					PromptTokens:            100,
					CompletionTokens:        2,
					TotalTokens:             102,
					PromptTokenDetails:      PromptTokenDetails{CachedTokens: 30, CacheWriteTokens: 5},
					CompletionTokensDetails: CompletionTokensDetails{ReasoningTokens: 1},
				},
				LogProbs: &LogProbs{
					Content: []LogProb{
						{Token: "A"},
					},
				},
			},
		},
		{
			ResponseMeta: &ResponseMeta{
				FinishReason: "stop",
				Usage: &TokenUsage{
					PromptTokens:            100,
					CompletionTokens:        8,
					TotalTokens:             108,
					PromptTokenDetails:      PromptTokenDetails{CachedTokens: 20, CacheWriteTokens: 10},
					CompletionTokensDetails: CompletionTokensDetails{ReasoningTokens: 3},
				},
				LogProbs: &LogProbs{
					Content: []LogProb{
						{Token: "B"},
					},
				},
			},
		},
		{
			ResponseMeta: &ResponseMeta{
				Usage: &TokenUsage{
					CompletionTokens: 5,
				},
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	meta := got.ResponseMeta

	want := &TokenUsage{
		PromptTokens:            100,
		CompletionTokens:        8,
		TotalTokens:             108,
		PromptTokenDetails:      PromptTokenDetails{CachedTokens: 30, CacheWriteTokens: 10},
		CompletionTokensDetails: CompletionTokensDetails{ReasoningTokens: 3},
	}

	if meta == nil ||
		meta.FinishReason != "stop" ||
		!reflect.DeepEqual(meta.Usage, want) {
		t.Fatalf("meta = %+v", meta)
	}

	tokens := meta.LogProbs.Content

	if len(tokens) != 2 ||
		tokens[0].Token != "A" ||
		tokens[1].Token != "B" {
		t.Fatalf("tokens = %+v", tokens)
	}
}

func TestConcatMessageMetaPresence(t *testing.T) {
	got, err := ConcatMessages([]*Message{
		{
			ResponseMeta: &ResponseMeta{
				FinishReason: "stop",
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if got.ResponseMeta == nil ||
		got.ResponseMeta.Usage != nil ||
		got.ResponseMeta.LogProbs != nil {
		t.Fatal("metadata presence was not preserved")
	}
}

func TestConcatMessageExtra(t *testing.T) {
	got, err := ConcatMessages([]*Message{
		{
			Extra: map[string]any{
				"text":  "A",
				"count": 1,
				"nested": map[string]any{
					"value": "X",
				},
			},
		},
		{
			Extra: map[string]any{
				"text":  "B",
				"count": 2,
				"nested": map[string]any{
					"value": "Y",
				},
			},
		},
	})

	want := map[string]any{
		"text":  "AB",
		"count": 2,
		"nested": map[string]any{
			"value": "XY",
		},
	}

	if err != nil ||
		!reflect.DeepEqual(got.Extra, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatMessageExtraConflict(t *testing.T) {
	_, err := ConcatMessages([]*Message{
		{Extra: map[string]any{"value": 1}},
		{Extra: map[string]any{"value": "A"}},
	})

	if err == nil {
		t.Fatal("expected type conflict")
	}
}

func TestConcatMessageToolCalls(t *testing.T) {
	i0, i1 := 0, 1

	got, err := ConcatMessages([]*Message{
		{
			Role: Assistant,
			ToolCalls: []ToolCall{
				{
					Index: &i1,
					ID:    "call_b",
					Type:  "function",
					Function: FunctionCall{
						Name:      "weather",
						Arguments: `{"city":`,
					},
				},
				{
					Index: &i0,
					ID:    "call_a",
					Type:  "function",
					Function: FunctionCall{
						Name:      "search",
						Arguments: `{"query":`,
					},
				},
			},
		},
		{
			ToolCalls: []ToolCall{
				{
					Index: &i1,
					Function: FunctionCall{
						Arguments: `"Beijing"}`,
					},
				},
				{
					Index: &i0,
					Function: FunctionCall{
						Arguments: `"Go"}`,
					},
				},
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	want := []ToolCall{
		{
			Index: &i0,
			ID:    "call_a",
			Type:  "function",
			Function: FunctionCall{
				Name:      "search",
				Arguments: `{"query":"Go"}`,
			},
		},
		{
			Index: &i1,
			ID:    "call_b",
			Type:  "function",
			Function: FunctionCall{
				Name:      "weather",
				Arguments: `{"city":"Beijing"}`,
			},
		},
	}

	if !reflect.DeepEqual(got.ToolCalls, want) {
		t.Fatalf("got %+v", got.ToolCalls)
	}
}

func TestConcatToolCallNilIndex(t *testing.T) {
	i0, i1 := 0, 1

	got, err := concatToolCalls([]ToolCall{
		{Index: &i1, ID: "indexed_b"},
		{ID: "independent_a"},
		{Index: &i0, ID: "indexed_a"},
		{ID: "independent_b"},
	})

	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"independent_a",
		"independent_b",
		"indexed_a",
		"indexed_b",
	}

	if len(got) != len(want) {
		t.Fatalf("got %d calls", len(got))
	}

	for i, id := range want {
		if got[i].ID != id {
			t.Fatalf("got %+v", got)
		}
	}
}

func TestConcatToolCallIdentityConflict(t *testing.T) {
	index := 0

	cases := [][]ToolCall{
		{
			{Index: &index, ID: "a"},
			{Index: &index, ID: "b"},
		},
		{
			{Index: &index, Type: "function"},
			{Index: &index, Type: "other"},
		},
		{
			{
				Index:    &index,
				Function: FunctionCall{Name: "a"},
			},
			{
				Index:    &index,
				Function: FunctionCall{Name: "b"},
			},
		},
	}

	for _, chunks := range cases {
		_, err := concatToolCalls(chunks)

		if err == nil {
			t.Fatal("expected identity conflict")
		}
	}
}

func TestConcatToolCallExtra(t *testing.T) {
	index := 0

	got, err := concatToolCalls([]ToolCall{
		{
			Index: &index,
			Extra: map[string]any{
				"text": "A",
			},
		},
		{
			Index: &index,
			Extra: map[string]any{
				"text": "B",
			},
		},
	})

	if err != nil || len(got) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}

	if got[0].Extra["text"] != "AB" {
		t.Fatalf("extra = %+v", got[0].Extra)
	}
}

func TestConcatToolCallExtraConflict(t *testing.T) {
	index := 0

	_, err := concatToolCalls([]ToolCall{
		{
			Index: &index,
			Extra: map[string]any{"value": 1},
		},
		{
			Index: &index,
			Extra: map[string]any{"value": "A"},
		},
	})

	if err == nil {
		t.Fatal("expected extra conflict")
	}
}

func TestConcatMessageToolFragments(t *testing.T) {
	index := 0

	got, err := ConcatMessages([]*Message{
		{
			ToolCalls: []ToolCall{
				{Index: &index, Function: FunctionCall{Name: "search", Arguments: `{"query":`}},
			},
		},
		{
			ToolCalls: []ToolCall{
				{Index: &index, Function: FunctionCall{Arguments: `"Go"}`}},
			},
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if len(got.ToolCalls) != 1 ||
		got.ToolCalls[0].Function.Name != "search" ||
		got.ToolCalls[0].Function.Arguments != `{"query":"Go"}` {
		t.Fatalf("got %+v", got)
	}
}

func TestConcatMessageOwnership(t *testing.T) {
	original := &Message{
		Extra: map[string]any{
			"text": "original",
		},
		ResponseMeta: &ResponseMeta{
			Usage: &TokenUsage{
				PromptTokens: 10,
			},
		},
	}

	got, err := ConcatMessages([]*Message{
		original,
	})

	if err != nil {
		t.Fatal(err)
	}

	got.Extra["text"] = "changed"
	got.ResponseMeta.Usage.PromptTokens = 20

	if original.Extra["text"] != "original" ||
		original.ResponseMeta.Usage.PromptTokens != 10 {
		t.Fatal("input was modified")
	}
}

func TestConcatMessageArray(t *testing.T) {
	single := &Message{Content: "X"}

	got, err := ConcatMessageArray([][]*Message{
		{{Content: "A"}, nil, nil},
		{{Content: "B"}, single, nil},
		{{Content: "C"}, nil, nil},
	})

	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 3 ||
		got[0].Content != "ABC" ||
		got[1] != single ||
		got[2] != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestConcatMessageArrayLength(t *testing.T) {
	_, err := ConcatMessageArray([][]*Message{
		{{Content: "A"}},
		{{Content: "B"}, {Content: "C"}},
	})

	if err == nil {
		t.Fatal("expected length mismatch")
	}
}

func TestConcatMessageArrayEmpty(t *testing.T) {
	got, err := ConcatMessageArray(nil)

	if err != nil || got != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatGenericArrayError(t *testing.T) {
	expected := errors.New("concat failed")

	concat := buildConcatGenericArray[int](
		func(items []*int) (*int, error) {
			return nil, expected
		},
	)

	a, b := 1, 2

	_, err := concat([][]*int{
		{&a},
		{&b},
	})

	if !errors.Is(err, expected) {
		t.Fatalf("got %v", err)
	}
}

func TestConcatMessageRegistry(t *testing.T) {
	got, err := internal.ConcatItems([]*Message{
		{Content: "A"},
		{Content: "B"},
	})

	if err != nil || got.Content != "AB" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatMessageArrayRegistry(t *testing.T) {
	got, err := internal.ConcatItems([][]*Message{
		{{Content: "A"}},
		{{Content: "B"}},
	})

	if err != nil ||
		len(got) != 1 ||
		got[0].Content != "AB" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestConcatMessageStream(t *testing.T) {
	reader, writer := Pipe[*Message](3)

	writer.Send(&Message{
		Role:    Assistant,
		Content: "Hello",
	}, nil)

	writer.Send(&Message{
		Content: " World",
	}, nil)

	writer.Send(&Message{
		ResponseMeta: &ResponseMeta{
			FinishReason: "stop",
			Usage: &TokenUsage{
				CompletionTokens: 2,
			},
		},
	}, nil)

	writer.Close()

	got, err := ConcatMessageStream(reader)

	if err != nil {
		t.Fatal(err)
	}

	if got.Role != Assistant ||
		got.Content != "Hello World" {
		t.Fatalf("got %+v", got)
	}

	if got.ResponseMeta == nil ||
		got.ResponseMeta.FinishReason != "stop" ||
		got.ResponseMeta.Usage == nil ||
		got.ResponseMeta.Usage.CompletionTokens != 2 {
		t.Fatal("incorrect response metadata")
	}

	select {
	case <-reader.st.closed:
	default:
		t.Fatal("reader was not closed")
	}
}

func TestConcatMessageStreamEmpty(t *testing.T) {
	reader, writer := Pipe[*Message](0)
	writer.Close()

	got, err := ConcatMessageStream(reader)

	if err != nil ||
		!reflect.DeepEqual(got, &Message{}) {
		t.Fatalf("got %+v, %v", got, err)
	}

	select {
	case <-reader.st.closed:
	default:
		t.Fatal("reader was not closed")
	}
}

func TestConcatMessageStreamSingle(t *testing.T) {
	original := &Message{
		Role:    Assistant,
		Content: "Hello",
	}

	reader := StreamReaderFromArray(
		[]*Message{original},
	)

	got, err := ConcatMessageStream(reader)

	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, original) {
		t.Fatalf("got %+v", got)
	}

	if got == original {
		t.Fatal("expected concatenated message")
	}
}

func TestConcatMessageStreamReadError(t *testing.T) {
	reader, writer := Pipe[*Message](3)

	expected := errors.New("upstream failed")

	writer.Send(&Message{
		Content: "partial",
	}, nil)

	writer.Send(nil, expected)

	writer.Send(&Message{
		Content: "unread",
	}, nil)

	writer.Close()

	got, err := ConcatMessageStream(reader)

	if got != nil || err != expected {
		t.Fatalf("got %+v, %v", got, err)
	}

	select {
	case <-reader.st.closed:
	default:
		t.Fatal("reader was not closed after error")
	}

	if len(reader.st.items) != 1 {
		t.Fatal("reader continued after upstream error")
	}
}

func TestConcatMessageStreamConcatError(t *testing.T) {
	reader, writer := Pipe[*Message](2)

	writer.Send(&Message{
		Role: User,
	}, nil)

	writer.Send(&Message{
		Role: Assistant,
	}, nil)

	writer.Close()

	got, err := ConcatMessageStream(reader)

	if got != nil || err == nil {
		t.Fatal("expected identity conflict")
	}

	select {
	case <-reader.st.closed:
	default:
		t.Fatal("reader was not closed after concat error")
	}
}

func TestConcatMessageStreamNilChunk(t *testing.T) {
	reader := StreamReaderFromArray(
		[]*Message{
			{Content: "A"},
			nil,
		},
	)

	got, err := ConcatMessageStream(reader)

	if got != nil || err == nil {
		t.Fatal("expected nil chunk error")
	}
}

func TestConcatMessageStreamNamedSourceEOF(t *testing.T) {
	source := StreamReaderFromArray(
		[]*Message{
			{Content: "A"},
		},
	)

	reader := MergeNamedStreamReaders(
		map[string]*StreamReader[*Message]{
			"model": source,
		},
	)

	got, err := ConcatMessageStream(reader)

	if got != nil {
		t.Fatal("unexpected successful concat")
	}

	name, ok := GetSourceName(err)

	if !ok || name != "model" {
		t.Fatalf("expected SourceEOF, got %v", err)
	}
}

func TestConcatMessageStreamConcurrentProducer(t *testing.T) {
	reader, writer := Pipe[*Message](0)

	done := make(chan struct{})

	go func() {
		defer close(done)
		defer writer.Close()

		for _, text := range []string{"A", "B", "C"} {
			if writer.Send(&Message{
				Content: text,
			}, nil) {
				return
			}
		}
	}()

	got, err := ConcatMessageStream(reader)

	<-done

	if err != nil || got.Content != "ABC" {
		t.Fatalf("got %+v, %v", got, err)
	}
}
