package model

import (
	"context"
	"errors"
	"fmt"
	"hino/schema"
	"reflect"
	"sync"
	"testing"
)

func mockResponse(text string) *schema.Message {
	return testResponse(schema.AssistantMessage(text, nil), schema.FinishStop, nil)
}

func mockRequest(text string) []*schema.Message {
	return []*schema.Message{{Role: schema.User, Content: text}}
}

func TestMockModelGenerate(t *testing.T) {
	first, second := mockResponse("first"), mockResponse("second")
	m := NewMockModel(MockStep{Chunks: []*schema.Message{first}}, MockStep{Chunks: []*schema.Message{second}})
	for i, want := range []*schema.Message{first, second} {
		got, err := m.Generate(context.Background(), mockRequest("test"))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("call %d: got %+v, err=%v; want %+v", i+1, got, err, want)
		}
	}
	if got := m.CallCount(); got != 2 {
		t.Fatalf("CallCount=%d, want 2", got)
	}
}

func TestMockModelExhausted(t *testing.T) {
	m := NewMockModel()
	got, err := m.Generate(context.Background(), mockRequest("exhausted"))
	if got != nil || !errors.Is(err, ErrMockExhausted) {
		t.Fatalf("got %+v, err=%v; want ErrMockExhausted", got, err)
	}
	// The agreed contract counts requests that enter Mock execution,
	// including exhausted requests.
	if n := m.CallCount(); n != 1 {
		t.Errorf("CallCount=%d, want 1", n)
	}
	if requests := m.Requests(); len(requests) != 1 {
		t.Errorf("Requests length=%d, want 1", len(requests))
	}
}

func TestMockModelError(t *testing.T) {
	expectedErr := errors.New("model unavailable")
	m := NewMockModel(MockStep{Err: expectedErr}, MockStep{Chunks: []*schema.Message{mockResponse("recovered")}})
	got, err := m.Generate(context.Background(), mockRequest("first"))
	if got != nil || !errors.Is(err, expectedErr) {
		t.Fatalf("got %+v, err=%v; want %v", got, err, expectedErr)
	}
	got, err = m.Generate(context.Background(), mockRequest("second"))
	if err != nil || got == nil || got.Content != "recovered" {
		t.Fatalf("next response=%+v, err=%v", got, err)
	}
	if m.CallCount() != 2 || len(m.Requests()) != 2 {
		t.Fatal("both attempts must be recorded")
	}
}

func TestMockModelCanceled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		context func() (context.Context, context.CancelFunc)
		want    error
	}{
		{"canceled", func() (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, cancel
		}, context.Canceled},
		{"deadline", func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 0)
		}, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewMockModel(MockStep{Chunks: []*schema.Message{mockResponse("ok")}})
			ctx, cancel := tc.context()
			defer cancel()
			got, err := m.Generate(ctx, mockRequest("canceled"))
			if got != nil || !errors.Is(err, tc.want) {
				t.Fatalf("got %+v, err=%v; want %v", got, err, tc.want)
			}
			if m.CallCount() != 0 || len(m.Requests()) != 0 {
				t.Fatal("canceled request must not consume or record a step")
			}
			got, err = m.Generate(context.Background(), mockRequest("valid"))
			if err != nil || got == nil || got.Content != "ok" {
				t.Fatalf("step was consumed: got %+v, err=%v", got, err)
			}
		})
	}
}

func TestMockModelRequests(t *testing.T) {
	m := NewMockModel(MockStep{Chunks: []*schema.Message{mockResponse("a")}}, MockStep{Chunks: []*schema.Message{mockResponse("b")}})
	want := [][]*schema.Message{mockRequest("first"), mockRequest("second")}
	for i := range want {
		if _, err := m.Generate(context.Background(), want[i]); err != nil {
			t.Fatal(err)
		}
	}
	got := m.Requests()
	if len(got) != len(want) {
		t.Fatal("wrong request count")
	}
	for i := range want {
		if !reflect.DeepEqual(got[i].Input, want[i]) {
			t.Fatalf("requests=%+v, want %+v", got, want)
		}
	}
}

func TestMockModelInvalidStep(t *testing.T) {
	m := NewMockModel(MockStep{})
	got, err := m.Generate(context.Background(), mockRequest("test"))
	if got != nil || err == nil {
		t.Fatalf("empty step: got %+v, err=%v; want non-nil error", got, err)
	}
}

func TestMockModelIsolation(t *testing.T) {
	t.Run("input request", func(t *testing.T) {
		m := NewMockModel(MockStep{Chunks: []*schema.Message{mockResponse("ok")}})
		req := mockRequest("original")
		req[0].ToolCalls = []schema.ToolCall{{ID: "call1", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}}}
		if _, err := m.Generate(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		req[0].Content = "changed"
		req[0].ToolCalls[0].Function.Arguments = `{}`
		got := m.Requests()[0].Input[0]
		if got.Content != "original" || got.ToolCalls[0].Function.Arguments != `{"port":8090}` {
			t.Errorf("recorded request mutated: %+v", got)
		}
	})

	t.Run("returned requests", func(t *testing.T) {
		m := NewMockModel(MockStep{Chunks: []*schema.Message{mockResponse("ok")}})
		req := mockRequest("original")
		req[0].ToolCalls = []schema.ToolCall{{ID: "call1", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}}}
		if _, err := m.Generate(context.Background(), req); err != nil {
			t.Fatal(err)
		}
		got := m.Requests()
		got[0].Input[0].Content = "changed"
		got[0].Input[0].ToolCalls[0].Function.Arguments = `{}`
		got[0] = MockRequest{}
		history := m.Requests()[0].Input
		if len(history) != 1 || history[0].Content != "original" ||
			len(history[0].ToolCalls) != 1 || history[0].ToolCalls[0].Function.Arguments != `{"port":8090}` {
			t.Errorf("internal request mutated: %+v", history)
		}
	})

	t.Run("constructor steps", func(t *testing.T) {
		response := mockResponse("original")
		response.ToolCalls = []schema.ToolCall{{ID: "call1", Function: schema.FunctionCall{Name: "query_port"}}}
		steps := []MockStep{{Chunks: []*schema.Message{response}}}
		m := NewMockModel(steps...)
		response.Content = "changed"
		response.ToolCalls[0].Function.Name = "changed"
		steps[0] = MockStep{Chunks: []*schema.Message{mockResponse("replaced")}}
		got, err := m.Generate(context.Background(), mockRequest("test"))
		if err != nil || got == nil || got.Content != "original" ||
			len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != "query_port" {
			t.Errorf("constructor state mutated: got %+v, err=%v", got, err)
		}
	})

	t.Run("returned response", func(t *testing.T) {
		// Share one source response across two scripted steps.
		response := mockResponse("original")
		response.ToolCalls = []schema.ToolCall{{ID: "call1", Function: schema.FunctionCall{Name: "query_port"}}}
		m := NewMockModel(MockStep{Chunks: []*schema.Message{response}}, MockStep{Chunks: []*schema.Message{response}})
		first, err := m.Generate(context.Background(), mockRequest("first"))
		if err != nil || first == nil {
			t.Fatalf("first=%+v, err=%v", first, err)
		}
		first.Content = "changed"
		first.ToolCalls[0].Function.Name = "changed"
		second, err := m.Generate(context.Background(), mockRequest("second"))
		if err != nil || second == nil || second.Content != "original" ||
			len(second.ToolCalls) != 1 || second.ToolCalls[0].Function.Name != "query_port" {
			t.Errorf("next response mutated: got %+v, err=%v", second, err)
		}
	})
}

func TestMockModelConcurrent(t *testing.T) {
	const n = 64
	steps := make([]MockStep, n)
	for i := range steps {
		steps[i] = MockStep{Chunks: []*schema.Message{mockResponse(fmt.Sprintf("response-%d", i))}}
	}
	m := NewMockModel(steps...)
	start := make(chan struct{})
	results := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			resp, err := m.Generate(context.Background(), mockRequest(fmt.Sprintf("request-%d", i)))
			if err != nil || resp == nil {
				t.Errorf("call %d: response=%+v, err=%v", i, resp, err)
				return
			}
			results <- resp.Content
			// Readers must also be protected while other goroutines write.
			_ = m.CallCount()
			_ = m.Requests()
		}(i)
	}
	close(start)
	wg.Wait()
	close(results)
	seen := make(map[string]bool, n)
	for response := range results {
		if seen[response] {
			t.Errorf("duplicate response %q", response)
		}
		seen[response] = true
	}
	for i := 0; i < n; i++ {
		if !seen[fmt.Sprintf("response-%d", i)] {
			t.Errorf("missing response %d", i)
		}
	}
	if m.CallCount() != n || len(m.Requests()) != n {
		t.Fatal("incorrect concurrent call count or request history")
	}
}

func testResponse(msg *schema.Message, reason schema.FinishReason, usage *schema.TokenUsage) *schema.Message {
	msg.ResponseMeta = &schema.ResponseMeta{FinishReason: string(reason), Usage: usage}
	return msg
}
