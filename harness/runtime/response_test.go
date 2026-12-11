package runtime

import (
	"errors"
	"hino/components/tool"
	"testing"

	"hino/schema"
)

func TestValidateModelResponse(t *testing.T) {
	tests := []struct {
		name     string
		response *schema.Message
		wantErr  error
	}{
		{
			name:     "valid_stop",
			response: testResponse(schema.AssistantMessage("answer", nil), schema.FinishStop, nil),
		},
		{
			name: "valid_tool_calls",
			response: makeToolResponse(
				schema.ToolCall{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `{"port":8090}`}},
			),
		},
		{
			name: "invalid_arguments_belong_to_tool",
			response: makeToolResponse(
				schema.ToolCall{ID: "call_001", Function: schema.FunctionCall{Name: "query_port", Arguments: `invalid json`}},
			),
		},
		{
			name:    "nil_response",
			wantErr: ErrInvalidModelResponse,
		},
		{
			name:     "wrong_role",
			response: testResponse(schema.UserMessage("answer"), schema.FinishStop, nil),
			wantErr:  ErrInvalidModelResponse,
		},
		{
			name:     "empty_answer",
			response: testResponse(schema.AssistantMessage(" ", nil), schema.FinishStop, nil),
			wantErr:  ErrInvalidModelResponse,
		},
		{
			name: "stop_contains_tool_calls",
			response: testResponse(&schema.Message{
				Role:    schema.Assistant,
				Content: "answer",
				ToolCalls: []schema.ToolCall{
					{ID: "1", Function: schema.FunctionCall{Name: "query_port"}},
				},
			}, schema.FinishStop, nil),
			wantErr: ErrInvalidModelResponse,
		},
		{
			name:     "empty_tool_calls",
			response: makeToolResponse(),
			wantErr:  ErrInvalidModelResponse,
		},
		{
			name:     "truncated",
			response: testResponse(schema.AssistantMessage("partial", nil), schema.FinishLength, nil),
			wantErr:  ErrModelOutputTruncated,
		},
		{
			name:     "refused",
			response: testResponse(schema.AssistantMessage("", nil), schema.FinishRefusal, nil),
			wantErr:  ErrModelRefused,
		},
		{
			name:     "unknown_finish_reason",
			response: testResponse(schema.AssistantMessage("answer", nil), schema.FinishUnknown, nil),
			wantErr:  ErrInvalidModelResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateModelResponse(tt.response)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"err=%v, want=%v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}

func TestValidateToolResults(t *testing.T) {
	calls := []schema.ToolCall{
		{ID: "1", Function: schema.FunctionCall{Name: "query_port"}},
		{ID: "2", Function: schema.FunctionCall{Name: "read_log"}},
	}

	tests := []struct {
		name    string
		results []tool.ExecutionResult
		wantErr error
	}{
		{
			name: "valid",
			results: []tool.ExecutionResult{
				{CallID: "1", Name: "query_port"},
				{CallID: "2", Name: "read_log"},
			},
		},
		{
			name: "tool_error_is_valid",
			results: []tool.ExecutionResult{
				{CallID: "1", Name: "query_port", IsError: true},
				{CallID: "2", Name: "read_log"},
			},
		},
		{
			name: "missing_result",
			results: []tool.ExecutionResult{
				{CallID: "1", Name: "query_port"},
			},
			wantErr: ErrInvalidToolResults,
		},
		{
			name: "wrong_order",
			results: []tool.ExecutionResult{
				{CallID: "2", Name: "read_log"},
				{CallID: "1", Name: "query_port"},
			},
			wantErr: ErrInvalidToolResults,
		},
		{
			name: "wrong_name",
			results: []tool.ExecutionResult{
				{CallID: "1", Name: "read_config"},
				{CallID: "2", Name: "read_log"},
			},
			wantErr: ErrInvalidToolResults,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateToolResults(calls, tt.results)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"err=%v, want=%v",
					err,
					tt.wantErr,
				)
			}
		})
	}
}
