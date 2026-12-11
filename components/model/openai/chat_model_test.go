package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hino/components/model"
	"hino/schema"
)

func newChatTest(t *testing.T, h http.HandlerFunc) *OpenAIModel {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	m, err := NewOpenAIModel(Config{BaseURL: s.URL, APIKey: "test", Model: "base", Timeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func chatInput() []*schema.Message { return []*schema.Message{{Role: schema.User, Content: "hello"}} }
func TestChatAdapterGenerate(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		for k, v := range map[string]string{"model": `"override"`, "temperature": "0", "top_p": "0.5", "max_completion_tokens": "32", "tool_choice": `"required"`} {
			if string(body[k]) != v {
				t.Errorf("%s=%s", k, body[k])
			}
		}
		if !strings.Contains(string(body["tools"]), `"query"`) {
			t.Error("missing tool schema")
		}
		fmt.Fprint(w, `{"choices":[{"index":0,"message":{"role":"assistant","content":null,"reasoning_content":"think","tool_calls":[{"id":"c1","type":"function","function":{"name":"search","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	})
	tool := &schema.ToolInfo{Name: "search", Desc: "search", ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"query": {Type: schema.String, Required: true}})}
	derived, err := m.WithTools([]*schema.ToolInfo{tool})
	if err != nil {
		t.Fatal(err)
	}
	got, err := derived.Generate(context.Background(), chatInput(), model.WithModel("override"), model.WithTemperature(0), model.WithTopP(.5), model.WithMaxTokens(32), model.WithToolChoice(schema.ToolChoiceForced, "search"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ReasoningContent != "think" || got.ResponseMeta.Usage.CompletionTokens != 2 || len(got.ToolCalls) != 1 || got.ToolCalls[0].Function.Name != "search" {
		t.Fatalf("%+v", got)
	}
}
func TestChatAdapterClearAndDefaults(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, ok := body["temperature"]; ok {
			t.Error("unset temperature must be omitted")
		}
		if _, ok := body["tools"]; ok {
			t.Error("tools not cleared")
		}
		fmt.Fprint(w, textResponse)
	})
	d, err := m.WithTools([]*schema.ToolInfo{{Name: "search"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Generate(context.Background(), chatInput(), model.WithTools(nil)); err != nil {
		t.Fatal(err)
	}
	if len(m.tools) != 0 {
		t.Fatal("base mutated")
	}
}
func TestChatAdapterStream(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, s := range []string{`{"choices":[{"index":0,"delta":{"role":"assistant","content":"A","reasoning_content":"think"}}]}`, `{"choices":[{"index":0,"delta":{"content":"B"},"finish_reason":"stop"}]}`, `{"choices":[],"usage":{"completion_tokens":3}}`, `[DONE]`} {
			fmt.Fprintf(w, "data: %s\n\n", s)
			w.(http.Flusher).Flush()
		}
	})
	sr, err := m.Stream(context.Background(), chatInput())
	if err != nil {
		t.Fatal(err)
	}
	got, err := schema.ConcatMessageStream(sr)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "AB" || got.ReasoningContent != "think" || got.ResponseMeta.FinishReason != "stop" || got.ResponseMeta.Usage.CompletionTokens != 3 {
		t.Fatalf("%+v", got)
	}
}
func TestChatAdapterIncomplete(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"A\"}}]}\n\n")
	})
	sr, err := m.Stream(context.Background(), chatInput())
	if err != nil {
		t.Fatal(err)
	}
	defer sr.Close()
	if _, err = sr.Recv(); err != nil {
		t.Fatal(err)
	}
	if _, err = sr.Recv(); !errors.Is(err, ErrIncompleteStream) {
		t.Fatalf("got %v", err)
	}
	if _, err = sr.Recv(); err != io.EOF {
		t.Fatalf("got %v", err)
	}
}
func TestChatAdapterCloseCancelsHTTP(t *testing.T) {
	closed := make(chan struct{})
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(closed)
	})
	sr, err := m.Stream(context.Background(), chatInput())
	if err != nil {
		t.Fatal(err)
	}
	sr.Close()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("HTTP request not canceled")
	}
}

func TestChatAdapterToolHistory(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		var body chatRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		if len(body.Messages) != 3 || len(body.Messages[1].ToolCalls) != 1 {
			t.Error("missing history")
			return
		}
		call := body.Messages[1].ToolCalls[0]
		if call.ID != "c1" || call.Function.Name != "search" || call.Function.Arguments != `{"q":"Go"}` || body.Messages[2].ToolCallID != "c1" {
			t.Errorf("bad history: %+v", body.Messages)
		}
		fmt.Fprint(w, textResponse)
	})
	input := append(chatInput(), &schema.Message{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c1", Type: "function", Function: schema.FunctionCall{Name: "search", Arguments: `{"q":"Go"}`}}}}, &schema.Message{Role: schema.Tool, ToolCallID: "c1", Content: "result"})
	if _, err := m.Generate(context.Background(), input); err != nil {
		t.Fatal(err)
	}
	if input[1].ToolCalls[0].Function.Name != "search" {
		t.Fatal("input was mutated")
	}
}

func TestChatAdapterInterleavedToolCalls(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, data := range []string{
			`{"choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":1,"id":"b","type":"function","function":{"name":"calc","arguments":"{\"x\":"}},{"index":0,"id":"a","type":"function","function":{"name":"search","arguments":"{\"q\":"}}]}}]}`,
			`{"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"Go\"}"}},{"index":1,"function":{"arguments":"2}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":4}}`, `[DONE]`,
		} {
			writeSSE(w, data)
		}
	})
	sr, err := m.Stream(context.Background(), chatInput())
	if err != nil {
		t.Fatal(err)
	}
	got, err := schema.ConcatMessageStream(sr)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.ToolCalls) != 2 || got.ToolCalls[0].ID != "a" || got.ToolCalls[0].Function.Arguments != `{"q":"Go"}` || got.ToolCalls[1].ID != "b" || got.ToolCalls[1].Function.Arguments != `{"x":2}` {
		t.Fatalf("bad calls: %+v", got.ToolCalls)
	}
	if got.ResponseMeta == nil || got.ResponseMeta.Usage == nil || got.ResponseMeta.Usage.CompletionTokens != 4 {
		t.Fatal("missing usage")
	}
}

func TestChatAdapterProviderStreamError(t *testing.T) {
	m := newChatTest(t, func(w http.ResponseWriter, r *http.Request) {
		writeSSE(w, `{"error":{"message":"failure","type":"server_error"}}`)
		writeSSE(w, `[DONE]`)
	})
	sr, err := m.Stream(context.Background(), chatInput())
	if err != nil {
		t.Fatal(err)
	}
	got, err := schema.ConcatMessageStream(sr)
	if got != nil || !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("got %+v, %v", got, err)
	}
}
