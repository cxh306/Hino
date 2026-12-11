package openai

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"hino/schema"
)

// Test fixture stores raw events only; real decoder and schema own aggregation.
type wireFixture struct{ chunks []string }

func (f *wireFixture) Add(chunk chatCompletionChunk) error {
	data, err := json.Marshal(chunk)
	if err != nil {
		return err
	}
	f.chunks = append(f.chunks, string(data), `{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`)
	_, err = f.Build()
	return err
}
func (f *wireFixture) Build() (*schema.Message, error) {
	var b strings.Builder
	for _, raw := range f.chunks {
		for _, line := range strings.Split(raw, "\n") {
			fmt.Fprintf(&b, "data: %s\n", line)
		}
		b.WriteByte('\n')
	}
	b.WriteString("data: [DONE]\n\n")
	return decodeTestStream(strings.NewReader(b.String()), nil)
}
func addChunks(t *testing.T, f *wireFixture, chunks ...string) {
	t.Helper()
	f.chunks = append(f.chunks, chunks...)
}

// 测试普通文本拼接。
func TestWireChunksText(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{"choices":[{"index":0,"delta":{"role":"assistant"}}]}`,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
		`{"choices":[{"index":0,"delta":{"content":" Agent"}}]}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
	)

	response, err := fixture.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.Role != schema.Assistant {
		t.Fatal("unexpected role")
	}

	if response.Content != "Hello Agent" {
		t.Fatalf(
			"unexpected content: %q",
			response.Content,
		)
	}

	if response.ResponseMeta.FinishReason != schema.FinishStop {
		t.Fatal("unexpected finish reason")
	}

	if response.ResponseMeta.Usage.InputTokens != 10 ||
		response.ResponseMeta.Usage.OutputTokens != 5 {
		t.Fatal("incorrect usage")
	}
}

// 测试多个 ToolCall 交错返回。
func TestWireChunksToolCalls(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,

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
						"index":1,
						"id":"call_002",
						"type":"function",
						"function":{
							"name":"read_config",
							"arguments":"{\"path\":"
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
				"delta":{
					"tool_calls":[{
						"index":1,
						"function":{
							"arguments":"\"server.yaml\"}"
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
	)

	response, err := fixture.Build()
	if err != nil {
		t.Fatal(err)
	}

	want := []schema.ToolCall{
		{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
		{ID: "call_002", Function: schema.FunctionCall{Name: "read_config", Arguments: `{"path":"server.yaml"}`}},
	}

	for i := range want {
		idx := i
		want[i].Index = &idx
		want[i].Type = "function"
	}
	if !reflect.DeepEqual(response.ToolCalls, want) {
		t.Fatalf(
			"got=%+v, want=%+v",
			response.ToolCalls,
			want,
		)
	}

	if response.ResponseMeta.FinishReason != schema.FinishToolCalls {
		t.Fatal("unexpected finish reason")
	}
}

// Usage 按 L2 的累计值最大值规则聚合，而不是累加。
func TestWireChunksUsage(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2}}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
	)

	response, err := fixture.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.ResponseMeta.Usage.TotalTokens() != 15 {
		t.Fatalf(
			"incorrect usage: %+v",
			response.ResponseMeta.Usage,
		)
	}
}

// 非法 Arguments 应交给 GenericTool 处理。
func TestWireChunksInvalidArguments(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{
			"choices":[{
				"index":0,
				"delta":{
					"tool_calls":[{
						"index":0,
						"id":"call_001",
						"function":{
							"name":"query_port",
							"arguments":"invalid json"
						}
					}]
				},
				"finish_reason":"tool_calls"
			}]
		}`,
	)

	response, err := fixture.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.ToolCalls[0].Function.Arguments != "invalid json" {
		t.Fatal("arguments were modified")
	}
}

func TestWireChunksMissingFinishReason(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
	)

	_, err := fixture.Build()

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWireChunksInvalidIndex(t *testing.T) {
	fixture := &wireFixture{}

	err := fixture.Add(chatCompletionChunk{
		Choices: []chatChunkChoice{
			{Index: 1},
		},
	})

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWireChunksMissingToolCallIndex(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{
			"choices":[{
				"index":0,
				"delta":{
					"tool_calls":[{
						"index":1,
						"id":"call_001",
						"function":{
							"name":"query_port",
							"arguments":"{}"
						}
					}]
				},
				"finish_reason":"tool_calls"
			}]
		}`,
	)

	_, err := fixture.Build()

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWireChunksConflictingMetadata(t *testing.T) {
	fixture := &wireFixture{}

	addChunks(
		t,
		fixture,
		`{
			"choices":[{
				"index":0,
				"delta":{
					"tool_calls":[{
						"index":0,
						"id":"call_001",
						"function":{"name":"query_port"}
					}]
				}
			}]
		}`,
	)

	err := fixture.Add(chatCompletionChunk{
		Choices: []chatChunkChoice{
			{
				Delta: chatDelta{
					ToolCalls: []chatToolDelta{
						{
							Index: 0,
							ID:    "call_002",
						},
					},
				},
			},
		},
	})

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWireChunksFinishReason(t *testing.T) {
	tests := []struct {
		name  string
		chunk string
		want  schema.FinishReason
	}{
		{
			name:  "length",
			chunk: `{"choices":[{"index":0,"delta":{"content":"partial"},"finish_reason":"length"}]}`,
			want:  schema.FinishLength,
		},
		{
			name:  "refusal",
			chunk: `{"choices":[{"index":0,"delta":{"refusal":"Cannot comply"},"finish_reason":"stop"}]}`,
			want:  schema.FinishRefusal,
		},
		{
			name:  "content_filter",
			chunk: `{"choices":[{"index":0,"delta":{},"finish_reason":"content_filter"}]}`,
			want:  schema.FinishRefusal,
		},
		{
			name:  "unknown",
			chunk: `{"choices":[{"index":0,"delta":{},"finish_reason":"unknown"}]}`,
			want:  schema.FinishUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := &wireFixture{}

			addChunks(t, fixture, tt.chunk)

			response, err := fixture.Build()
			if err != nil {
				t.Fatal(err)
			}

			if response.ResponseMeta.FinishReason != string(tt.want) {
				t.Fatalf(
					"got=%s, want=%s",
					response.ResponseMeta.FinishReason,
					tt.want,
				)
			}
		})
	}
}
