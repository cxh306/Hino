package runtime

import (
	"fmt"
	"hino/components/tool"
	"strings"

	"hino/schema"
)

func validateModelResponse(
	response *schema.Message,
) error {
	if response == nil {
		return fmt.Errorf(
			"%w: nil response",
			ErrInvalidModelResponse,
		)
	}

	message := response
	finish, _ := modelMetadata(response)

	if message.Role != schema.Assistant {
		return fmt.Errorf(
			"%w: unexpected role %q",
			ErrInvalidModelResponse,
			message.Role,
		)
	}

	switch finish {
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
			finish,
		)
	}
}

func validateToolResults(
	calls []schema.ToolCall,
	results []tool.ExecutionResult,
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

		if call.Function.Name != result.Name {
			return fmt.Errorf(
				"%w: tool name mismatch at index %d",
				ErrInvalidToolResults,
				i,
			)
		}
	}

	return nil
}

func modelMetadata(msg *schema.Message) (schema.FinishReason, schema.TokenUsage) {
	if msg == nil || msg.ResponseMeta == nil {
		return schema.FinishUnknown, schema.TokenUsage{}
	}
	var usage schema.TokenUsage
	if msg.ResponseMeta.Usage != nil {
		usage = *msg.ResponseMeta.Usage
	}
	return schema.FinishReason(msg.ResponseMeta.FinishReason), usage
}
