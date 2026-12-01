package runtime

import (
	"fmt"
	"strings"

	"hino/schema"
)

func validateModelResponse(
	response *schema.GenerateResponse,
) error {
	if response == nil {
		return fmt.Errorf(
			"%w: nil response",
			ErrInvalidModelResponse,
		)
	}

	message := response.Message

	if message.Role != schema.RoleAssistant {
		return fmt.Errorf(
			"%w: unexpected role %q",
			ErrInvalidModelResponse,
			message.Role,
		)
	}

	switch response.FinishReason {
	case schema.FinishStop:
		if len(message.ToolCalls) != 0 {
			return fmt.Errorf(
				"%w: stop response contains tool calls",
				ErrInvalidModelResponse,
			)
		}

		if strings.TrimSpace(message.Content) == "" {
			return fmt.Errorf(
				"%w: empty final answer",
				ErrInvalidModelResponse,
			)
		}

		return nil

	case schema.FinishToolCalls:
		return validateResponseToolCalls(message.ToolCalls)

	case schema.FinishLength:
		return ErrModelOutputTruncated

	case schema.FinishRefusal:
		return ErrModelRefused

	default:
		return fmt.Errorf(
			"%w: unsupported finish reason %q",
			ErrInvalidModelResponse,
			response.FinishReason,
		)
	}
}

func validateResponseToolCalls(
	calls []schema.ToolCall,
) error {
	if len(calls) == 0 {
		return fmt.Errorf(
			"%w: empty tool calls",
			ErrInvalidModelResponse,
		)
	}

	seen := make(map[string]struct{}, len(calls))

	for i, call := range calls {
		if strings.TrimSpace(call.ID) == "" {
			return fmt.Errorf(
				"%w: empty call id at index %d",
				ErrInvalidModelResponse,
				i,
			)
		}

		if strings.TrimSpace(call.Name) == "" {
			return fmt.Errorf(
				"%w: empty tool name at index %d",
				ErrInvalidModelResponse,
				i,
			)
		}

		if _, exists := seen[call.ID]; exists {
			return fmt.Errorf(
				"%w: duplicate call id %q",
				ErrInvalidModelResponse,
				call.ID,
			)
		}

		seen[call.ID] = struct{}{}
	}

	return nil
}

func validateToolResults(
	calls []schema.ToolCall,
	results []schema.ToolResult,
) error {
	if len(calls) != len(results) {
		return fmt.Errorf(
			"%w: expected %d results, got %d",
			ErrInvalidToolResults,
			len(calls),
			len(results),
		)
	}

	for i, call := range calls {
		result := results[i]

		if call.ID != result.CallID {
			return fmt.Errorf(
				"%w: call id mismatch at index %d",
				ErrInvalidToolResults,
				i,
			)
		}

		if call.Name != result.Name {
			return fmt.Errorf(
				"%w: tool name mismatch at index %d",
				ErrInvalidToolResults,
				i,
			)
		}
	}

	return nil
}
