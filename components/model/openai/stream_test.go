package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"hino/schema"
)

func newTestStreamingModel(
	t *testing.T,
	handler http.HandlerFunc,
) *OpenAIModel {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	model, err := NewOpenAIModel(Config{
		BaseURL: server.URL + "/v1",
		APIKey:  "test-key",
		Model:   "test-model",
		Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	return model
}

func writeSSE(
	w http.ResponseWriter,
	data string,
) {
	fmt.Fprintf(w, "data: %s\n\n", data)
}

func TestOpenAIModelStream(t *testing.T) {
	firstDeltaReceived := make(chan struct{})

	model := newTestStreamingModel(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			var request chatRequest

			if err := json.NewDecoder(r.Body).
				Decode(&request); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if !request.Stream {
				t.Error("stream must be enabled")
			}

			if request.StreamOptions == nil ||
				!request.StreamOptions.IncludeUsage {
				t.Error("stream usage must be enabled")
			}

			w.Header().Set(
				"Content-Type",
				"text/event-stream",
			)

			flusher := w.(http.Flusher)

			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
			)

			flusher.Flush()

			// 等待客户端收到第一个 Delta。
			select {
			case <-firstDeltaReceived:
			case <-r.Context().Done():
				return
			}

			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"content":" Agent"}}]}`,
			)

			writeSSE(w,
				`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
			)

			writeSSE(w,
				`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
			)

			writeSSE(w, "[DONE]")

			flusher.Flush()
		},
	)

	var received strings.Builder

	response, err := model.Stream(
		context.Background(),
		schema.GenerateRequest{
			History: []schema.Message{
				schema.UserMessage("Say hello"),
			},
			MaxOutputTokens: 128,
		},
		func(delta string) error {
			if received.Len() == 0 {
				close(firstDeltaReceived)
			}

			received.WriteString(delta)
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if received.String() != "Hello Agent" {
		t.Fatalf(
			"unexpected deltas: %q",
			received.String(),
		)
	}

	if response.Message.Content != received.String() {
		t.Fatal("aggregated content differs from deltas")
	}

	if response.FinishReason != schema.FinishStop {
		t.Fatal("unexpected finish reason")
	}

	if response.Usage.TotalTokens() != 15 {
		t.Fatal("usage was lost")
	}
}

// 测试不完整及非法响应。
func TestDecodeStreamErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{
			name: "missing_done",
			input: `data: {"choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":"stop"}]}` +
				"\n\n",
			wantErr: ErrIncompleteStream,
		},
		{
			name:    "missing_finish_reason",
			input:   "data: [DONE]\n\n",
			wantErr: ErrInvalidStream,
		},
		{
			name:    "invalid_chunk",
			input:   "data: invalid-json\n\n",
			wantErr: ErrInvalidStream,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response, err := decodeStream(
				strings.NewReader(tt.input),
				nil,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"got=%v, want=%v",
					err,
					tt.wantErr,
				)
			}

			if response != nil {
				t.Fatal("invalid stream returned a response")
			}
		})
	}
}

// Callback 返回错误时必须停止读取。
func TestDecodeStreamCallbackError(t *testing.T) {
	callbackErr := errors.New("consumer stopped")

	input := `data: {"choices":[{"index":0,"delta":{"content":"Hello"}}]}` +
		"\n\n" +
		`data: {"choices":[{"index":0,"delta":{"content":" Agent"},"finish_reason":"stop"}]}` +
		"\n\n" +
		"data: [DONE]\n\n"

	callbackCalls := 0

	response, err := decodeStream(
		strings.NewReader(input),
		func(delta string) error {
			callbackCalls++
			return callbackErr
		},
	)

	if !errors.Is(err, callbackErr) {
		t.Fatalf("unexpected error: %v", err)
	}

	if response != nil {
		t.Fatal("unexpected successful response")
	}

	if callbackCalls != 1 {
		t.Fatal("decoder continued after callback error")
	}
}

// 单个 SSE Event 没有超限，
// 但整个 Stream 超过累计大小限制。
func TestDecodeStreamTooLarge(t *testing.T) {
	input := strings.Repeat(
		": heartbeat\n",
		maxStreamBytes/len(": heartbeat\n")+2,
	)

	_, err := decodeStream(
		strings.NewReader(input),
		nil,
	)

	if !errors.Is(err, ErrStreamTooLarge) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 测试 HTTP Context 取消。
func TestOpenAIModelStreamCanceled(t *testing.T) {
	model := newTestStreamingModel(
		t,
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(
				"Content-Type",
				"text/event-stream",
			)

			writeSSE(w,
				`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
			)

			w.(http.Flusher).Flush()

			<-r.Context().Done()
		},
	)

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	response, err := model.Stream(
		ctx,
		schema.GenerateRequest{
			History: []schema.Message{
				schema.UserMessage("Say hello"),
			},
		},
		func(delta string) error {
			cancel()
			return nil
		},
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if response != nil {
		t.Fatal("canceled stream returned a response")
	}
}

func TestDecodeStreamToolCall(t *testing.T) {
	chunks := []string{
		`{
			"choices":[{
				"index":0,
				"delta":{
					"tool_calls":[{
						"index":0,
						"id":"call_001",
						"type":"function",
						"function":{
							"name":"query_port",
							"arguments":"{\"port\":"
						}
					}]
				}
			}]
		}`,
		`{
			"choices":[{
				"index":0,
				"delta":{
					"tool_calls":[{
						"index":0,
						"function":{
							"arguments":"8090}"
						}
					}]
				}
			}]
		}`,
		`{
			"choices":[{
				"index":0,
				"delta":{},
				"finish_reason":"tool_calls"
			}]
		}`,
	}

	var input strings.Builder

	for _, chunk := range chunks {
		// SSE 多行数据的每行都需要 data: 前缀。
		for _, line := range strings.Split(chunk, "\n") {
			fmt.Fprintf(&input, "data: %s\n", line)
		}

		input.WriteByte('\n')
	}

	input.WriteString("data: [DONE]\n\n")

	callbackCalls := 0

	response, err := decodeStream(
		strings.NewReader(input.String()),
		func(delta string) error {
			callbackCalls++
			return nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if response.FinishReason != schema.FinishToolCalls {
		t.Fatal("unexpected finish reason")
	}

	if len(response.Message.ToolCalls) != 1 {
		t.Fatal("expected one tool call")
	}

	want := schema.ToolCall{
		ID:        "call_001",
		Name:      "query_port",
		Arguments: `{"port":8090}`,
	}

	if !reflect.DeepEqual(response.Message.ToolCalls[0], want) {
		t.Fatalf(
			"unexpected tool call: %+v",
			response.Message.ToolCalls[0],
		)
	}

	if callbackCalls != 0 {
		t.Fatal("tool arguments must not enter text callback")
	}
}
