package openai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"hino/schema"
)

func toChatRequest(modelName string, request schema.GenerateRequest, tokenLimitField TokenLimitField) (chatRequest, error) {
	if len(request.History) == 0 {
		return chatRequest{}, fmt.Errorf("message history is empty")
	}
	if request.MaxOutputTokens < 0 {
		return chatRequest{}, fmt.Errorf("max output tokens cannot be negative")
	}
	temp := float64(request.Temperature)
	if math.IsNaN(temp) || math.IsInf(temp, 0) || temp < 0 || temp > 2 {
		return chatRequest{}, fmt.Errorf("temperature must be between 0 and 2")
	}
	out := chatRequest{Model: modelName, Messages: make([]chatMessage, 0, len(request.History)), Temperature: temp}
	switch tokenLimitField {
	case TokenLimitCompletion:
		out.MaxCompletionTokens = int(request.MaxOutputTokens)
	case TokenLimitLegacy:
		out.MaxTokens = int(request.MaxOutputTokens)
	default:
		return chatRequest{}, fmt.Errorf("invalid token limit field")
	}
	for i, message := range request.History {
		converted, err := toChatMessage(message)
		if err != nil {
			return chatRequest{}, fmt.Errorf("message %d: %w", i, err)
		}
		out.Messages = append(out.Messages, converted)
	}
	names := make(map[string]struct{}, len(request.ToolInfo))
	for i, tool := range request.ToolInfo {
		if strings.TrimSpace(tool.Name) == "" {
			return chatRequest{}, fmt.Errorf("tool %d: empty name", i)
		}
		if _, ok := names[tool.Name]; ok {
			return chatRequest{}, fmt.Errorf("tool %d: duplicate name", i)
		}
		names[tool.Name] = struct{}{}
		params := bytes.TrimSpace(tool.Parameters)
		if len(params) == 0 || params[0] != '{' || !json.Valid(params) {
			return chatRequest{}, fmt.Errorf("tool %d: parameters must be a JSON object", i)
		}
		out.Tools = append(out.Tools, toChatTool(tool))
	}

	out.ResponseFormat = convertResponseFormat(request.ResponseFormat)

	return out, nil
}

func toChatMessage(message schema.Message) (chatMessage, error) {
	out := chatMessage{Role: string(message.Role)}
	content := message.Content
	switch out.Role {
	case "system", "user":
		if len(message.ToolCalls) != 0 || message.ToolCallID != "" {
			return chatMessage{}, fmt.Errorf("unexpected tool fields")
		}
		out.Content = &content
	case "assistant":
		if message.ToolCallID != "" {
			return chatMessage{}, fmt.Errorf("unexpected tool_call_id")
		}
		if content != "" || len(message.ToolCalls) == 0 {
			out.Content = &content
		}
		ids := make(map[string]struct{}, len(message.ToolCalls))
		for _, call := range message.ToolCalls {
			if strings.TrimSpace(call.ID) == "" || strings.TrimSpace(call.Name) == "" {
				return chatMessage{}, fmt.Errorf("tool call ID and name are required")
			}
			if _, ok := ids[call.ID]; ok {
				return chatMessage{}, fmt.Errorf("duplicate tool call ID")
			}
			ids[call.ID] = struct{}{}
			out.ToolCalls = append(out.ToolCalls, chatToolCall{ID: call.ID, Type: "function", Function: chatFunctionCall{Name: call.Name, Arguments: call.Arguments}})
		}
	case "tool":
		if strings.TrimSpace(message.ToolCallID) == "" || len(message.ToolCalls) != 0 {
			return chatMessage{}, fmt.Errorf("invalid tool message")
		}
		out.ToolCallID = message.ToolCallID
		out.Content = &content // IsError is internal; Content must carry the error information.
	default:
		return chatMessage{}, fmt.Errorf("unsupported message role")
	}
	return out, nil
}

func toChatTool(tool schema.ToolInfo) chatTool {
	return chatTool{Type: "function", Function: chatFunction{Name: tool.Name, Description: tool.Description, Parameters: bytes.Clone(tool.Parameters)}}
}

func fromChatResponse(response chatResponse) (*schema.GenerateResponse, error) {
	if len(response.Choices) != 1 {
		return nil, fmt.Errorf("expected exactly one choice, got %d", len(response.Choices))
	}
	choice := response.Choices[0]
	if choice.Index != 0 || choice.Message.Role != "assistant" {
		return nil, fmt.Errorf("invalid assistant choice")
	}
	finish := fromFinishReason(choice.FinishReason)
	message := schema.Message{Role: schema.Role("assistant")}
	if choice.Message.Content != nil {
		message.Content = *choice.Message.Content
	}
	if choice.Message.Refusal != nil && *choice.Message.Refusal != "" {
		finish = schema.FinishRefusal
		if message.Content == "" {
			message.Content = *choice.Message.Refusal
		}
	}
	switch finish {
	case schema.FinishToolCalls:
		if len(choice.Message.ToolCalls) == 0 {
			return nil, fmt.Errorf("tool_calls finish reason without tool calls")
		}
		ids := make(map[string]struct{}, len(choice.Message.ToolCalls))
		for _, call := range choice.Message.ToolCalls {
			if call.Type != "function" || strings.TrimSpace(call.ID) == "" || strings.TrimSpace(call.Function.Name) == "" {
				return nil, fmt.Errorf("invalid function tool call")
			}
			if _, ok := ids[call.ID]; ok {
				return nil, fmt.Errorf("duplicate tool call ID")
			}
			ids[call.ID] = struct{}{}
			// Do not parse Arguments here. The Tool Executor owns parameter validation.
			message.ToolCalls = append(message.ToolCalls, schema.ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments})
		}
	case schema.FinishStop:
		if len(choice.Message.ToolCalls) != 0 {
			return nil, fmt.Errorf("stop finish reason with tool calls")
		}
		if choice.Message.Content == nil {
			return nil, fmt.Errorf("stop finish reason without content")
		}
	default:
		// Never expose partial/refused/unknown calls as executable tool calls.
	}
	var usage schema.TokenUsage
	if response.Usage != nil {
		usage = fromChatUsage(*response.Usage)
	}
	return &schema.GenerateResponse{Message: message, FinishReason: finish, Usage: usage}, nil
}

func fromFinishReason(reason string) schema.FinishReason {
	switch reason {
	case "stop":
		return schema.FinishStop
	case "tool_calls":
		return schema.FinishToolCalls
	case "length":
		return schema.FinishLength
	case "content_filter":
		return schema.FinishRefusal
	default:
		return schema.FinishUnknown
	}
}

func fromChatUsage(usage chatUsage) schema.TokenUsage {
	out := schema.TokenUsage{InputTokens: usage.PromptTokens, OutputTokens: usage.CompletionTokens}
	if usage.PromptTokensDetails != nil {
		out.CacheReadTokens = usage.PromptTokensDetails.CachedTokens
		out.CacheWriteTokens = usage.PromptTokensDetails.CacheWriteTokens
	}
	if usage.CompletionTokensDetails != nil {
		out.ReasoningTokens = usage.CompletionTokensDetails.ReasoningTokens
	}
	return out
}

func convertResponseFormat(
	format *schema.ResponseFormat,
) *chatResponseFormat {
	if format == nil {
		return nil
	}

	return &chatResponseFormat{
		Type: "json_schema",
		JSONSchema: &chatJSONSchema{
			Name:   format.Name,
			Schema: format.Schema,
			Strict: format.Strict,
		},
	}
}

func normalizeStreamFinishReason(
	reason string,
	refused bool,
) schema.FinishReason {
	if refused {
		return schema.FinishRefusal
	}

	switch reason {
	case "stop":
		return schema.FinishStop

	case "tool_calls":
		return schema.FinishToolCalls

	case "length":
		return schema.FinishLength

	case "content_filter", "refusal":
		return schema.FinishRefusal

	default:
		return schema.FinishUnknown
	}
}
