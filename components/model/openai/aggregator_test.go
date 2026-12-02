package openai

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"hino/schema"
)

func addChunks(
	t *testing.T,
	aggregator *deltaAggregator,
	chunks ...string,
) {
	t.Helper()

	for _, raw := range chunks {
		var chunk chatCompletionChunk

		if err := json.Unmarshal(
			[]byte(raw),
			&chunk,
		); err != nil {
			t.Fatal(err)
		}

		if err := aggregator.Add(chunk); err != nil {
			t.Fatal(err)
		}
	}
}

// 测试普通文本拼接。
func TestAggregatorText(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
		`{"choices":[{"index":0,"delta":{"role":"assistant"}}]}`,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
		`{"choices":[{"index":0,"delta":{"content":" Agent"}}]}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
	)

	response, err := aggregator.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.Message.Role != schema.RoleAssistant {
		t.Fatal("unexpected role")
	}

	if response.Message.Content != "Hello Agent" {
		t.Fatalf(
			"unexpected content: %q",
			response.Message.Content,
		)
	}

	if response.FinishReason != schema.FinishStop {
		t.Fatal("unexpected finish reason")
	}

	if response.Usage.InputTokens != 10 ||
		response.Usage.OutputTokens != 5 {
		t.Fatal("incorrect usage")
	}
}

// 测试多个 ToolCall 交错返回。
func TestAggregatorToolCalls(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,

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

	response, err := aggregator.Build()
	if err != nil {
		t.Fatal(err)
	}

	want := []schema.ToolCall{
		{
			ID:        "call_001",
			Name:      "query_port",
			Arguments: `{"port":8090}`,
		},
		{
			ID:        "call_002",
			Name:      "read_config",
			Arguments: `{"path":"server.yaml"}`,
		},
	}

	if !reflect.DeepEqual(response.Message.ToolCalls, want) {
		t.Fatalf(
			"got=%+v, want=%+v",
			response.Message.ToolCalls,
			want,
		)
	}

	if response.FinishReason != schema.FinishToolCalls {
		t.Fatal("unexpected finish reason")
	}
}

// Usage 应覆盖，而不是累加。
func TestAggregatorUsage(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":2}}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
	)

	response, err := aggregator.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.Usage.TotalTokens() != 15 {
		t.Fatalf(
			"incorrect usage: %+v",
			response.Usage,
		)
	}
}

// 非法 Arguments 应交给 GenericTool 处理。
func TestAggregatorInvalidArguments(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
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

	response, err := aggregator.Build()
	if err != nil {
		t.Fatal(err)
	}

	if response.Message.ToolCalls[0].Arguments != "invalid json" {
		t.Fatal("arguments were modified")
	}
}

func TestAggregatorMissingFinishReason(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
		`{"choices":[{"index":0,"delta":{"content":"Hello"}}]}`,
	)

	_, err := aggregator.Build()

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAggregatorInvalidIndex(t *testing.T) {
	aggregator := newDeltaAggregator()

	err := aggregator.Add(chatCompletionChunk{
		Choices: []chatChunkChoice{
			{Index: 1},
		},
	})

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAggregatorMissingToolCallIndex(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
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

	_, err := aggregator.Build()

	if !errors.Is(err, ErrInvalidStream) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAggregatorConflictingMetadata(t *testing.T) {
	aggregator := newDeltaAggregator()

	addChunks(
		t,
		aggregator,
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

	err := aggregator.Add(chatCompletionChunk{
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

func TestAggregatorFinishReason(t *testing.T) {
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
			aggregator := newDeltaAggregator()

			addChunks(t, aggregator, tt.chunk)

			response, err := aggregator.Build()
			if err != nil {
				t.Fatal(err)
			}

			if response.FinishReason != tt.want {
				t.Fatalf(
					"got=%s, want=%s",
					response.FinishReason,
					tt.want,
				)
			}
		})
	}
}
