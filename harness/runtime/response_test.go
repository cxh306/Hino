package runtime

import (
	"errors"
	"testing"

	"hino/schema"
)

func TestValidateModelResponse(t *testing.T) {
	tests := []struct {
		name     string
		response *schema.GenerateResponse
		wantErr  error
	}{
		{
			name: "valid_stop",
			response: &schema.GenerateResponse{
				Message:      schema.AssistantMessage("answer"),
				FinishReason: schema.FinishStop,
			},
		},
		{
			name: "valid_tool_calls",
			response: makeToolResponse(
				schema.ToolCall{
					ID:        "call_001",
					Name:      "query_port",
					Arguments: `{"port":8090}`,
				},
			),
		},
		{
			name: "invalid_arguments_belong_to_tool",
			response: makeToolResponse(
				schema.ToolCall{
					ID:        "call_001",
					Name:      "query_port",
					Arguments: `invalid json`,
				},
			),
		},
		{
			name:    "nil_response",
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "wrong_role",
			response: &schema.GenerateResponse{
				Message:      schema.UserMessage("answer"),
				FinishReason: schema.FinishStop,
			},
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "empty_answer",
			response: &schema.GenerateResponse{
				Message:      schema.AssistantMessage(" "),
				FinishReason: schema.FinishStop,
			},
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "stop_contains_tool_calls",
			response: &schema.GenerateResponse{
				Message: schema.Message{
					Role:    schema.RoleAssistant,
					Content: "answer",
					ToolCalls: []schema.ToolCall{
						{ID: "1", Name: "query_port"},
					},
				},
				FinishReason: schema.FinishStop,
			},
			wantErr: ErrInvalidModelResponse,
		},
		{
			name:     "empty_tool_calls",
			response: makeToolResponse(),
			wantErr:  ErrInvalidModelResponse,
		},
		{
			name: "empty_call_id",
			response: makeToolResponse(
				schema.ToolCall{Name: "query_port"},
			),
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "empty_tool_name",
			response: makeToolResponse(
				schema.ToolCall{ID: "1"},
			),
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "duplicate_call_id",
			response: makeToolResponse(
				schema.ToolCall{ID: "1", Name: "query_port"},
				schema.ToolCall{ID: "1", Name: "read_log"},
			),
			wantErr: ErrInvalidModelResponse,
		},
		{
			name: "truncated",
			response: &schema.GenerateResponse{
				Message:      schema.AssistantMessage("partial"),
				FinishReason: schema.FinishLength,
			},
			wantErr: ErrModelOutputTruncated,
		},
		{
			name: "refused",
			response: &schema.GenerateResponse{
				Message:      schema.AssistantMessage(""),
				FinishReason: schema.FinishRefusal,
			},
			wantErr: ErrModelRefused,
		},
		{
			name: "unknown_finish_reason",
			response: &schema.GenerateResponse{
				Message:      schema.AssistantMessage("answer"),
				FinishReason: schema.FinishUnknown,
			},
			wantErr: ErrInvalidModelResponse,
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
		{ID: "1", Name: "query_port"},
		{ID: "2", Name: "read_log"},
	}

	tests := []struct {
		name    string
		results []schema.ToolResult
		wantErr error
	}{
		{
			name: "valid",
			results: []schema.ToolResult{
				{CallID: "1", Name: "query_port"},
				{CallID: "2", Name: "read_log"},
			},
		},
		{
			name: "tool_error_is_valid",
			results: []schema.ToolResult{
				{CallID: "1", Name: "query_port", IsError: true},
				{CallID: "2", Name: "read_log"},
			},
		},
		{
			name: "missing_result",
			results: []schema.ToolResult{
				{CallID: "1", Name: "query_port"},
			},
			wantErr: ErrInvalidToolResults,
		},
		{
			name: "wrong_order",
			results: []schema.ToolResult{
				{CallID: "2", Name: "read_log"},
				{CallID: "1", Name: "query_port"},
			},
			wantErr: ErrInvalidToolResults,
		},
		{
			name: "wrong_name",
			results: []schema.ToolResult{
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
