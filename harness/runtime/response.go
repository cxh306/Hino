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
		if len(message.ToolCalls) == 0 {
			return ErrInvalidModelResponse
		}

		return nil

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
