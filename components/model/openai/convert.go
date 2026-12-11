package openai

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"hino/components/model"
	"hino/schema"
)

func toChatRequest(input []*schema.Message, opts *model.Options, tokenLimitField TokenLimitField, format *schema.ResponseFormat) (chatRequest, error) {
	if len(input) == 0 {
		return chatRequest{}, fmt.Errorf("message history is empty")
	}
	if opts.Model == nil || strings.TrimSpace(*opts.Model) == "" {
		return chatRequest{}, fmt.Errorf("model is required")
	}
	out := chatRequest{Model: *opts.Model, Messages: make([]chatMessage, 0, len(input)), Temperature: opts.Temperature, TopP: opts.TopP, Stop: opts.Stop, ResponseFormat: convertResponseFormat(format)}
	if opts.Temperature != nil {
		v := float64(*opts.Temperature)
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 2 {
			return chatRequest{}, fmt.Errorf("temperature must be between 0 and 2")
		}
	}
	if opts.TopP != nil {
		v := float64(*opts.TopP)
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return chatRequest{}, fmt.Errorf("top_p must be between 0 and 1")
		}
	}
	var limit *int
	if opts.MaxTokens != nil {
		limit = opts.MaxTokens
		if *limit < 0 {
			return chatRequest{}, fmt.Errorf("max tokens cannot be negative")
		}
	}
	switch tokenLimitField {
	case TokenLimitCompletion:
		out.MaxCompletionTokens = limit
	case TokenLimitLegacy:
		out.MaxTokens = limit
	default:
		return chatRequest{}, fmt.Errorf("invalid token limit field")
	}
	for i, msg := range input {
		if msg == nil {
			return chatRequest{}, fmt.Errorf("nil message at %d", i)
		}
		converted, err := toChatMessage(msg)
		if err != nil {
			return chatRequest{}, fmt.Errorf("message %d: %w", i, err)
		}
		out.Messages = append(out.Messages, converted)
	}
	var err error
	out.Tools, err = toChatTools(opts.Tools)
	if err != nil {
		return chatRequest{}, err
	}
	if len(opts.AllowedToolNames) > 0 {
		allowed := map[string]bool{}
		for _, n := range opts.AllowedToolNames {
			allowed[n] = true
		}
		filtered := make([]chatTool, 0, len(out.Tools))
		for _, t := range out.Tools {
			if allowed[t.Function.Name] {
				filtered = append(filtered, t)
				delete(allowed, t.Function.Name)
			}
		}
		if len(allowed) > 0 {
			return chatRequest{}, fmt.Errorf("unknown allowed tool")
		}
		out.Tools = filtered
	}
	if opts.ToolChoice != nil {
		switch *opts.ToolChoice {
		case schema.ToolChoiceForbidden:
			out.ToolChoice = "none"
		case schema.ToolChoiceAllowed:
			out.ToolChoice = "auto"
		case schema.ToolChoiceForced:
			if len(out.Tools) == 0 {
				return chatRequest{}, fmt.Errorf("forced tool choice requires tools")
			}
			out.ToolChoice = "required"
		default:
			return chatRequest{}, fmt.Errorf("unsupported tool choice")
		}
		if len(out.Tools) == 0 {
			out.ToolChoice = nil
		}
	}
	return out, nil
}

func toChatTools(tools []*schema.ToolInfo) ([]chatTool, error) {
	var out []chatTool
	names := map[string]bool{}
	for i, t := range tools {
		if t == nil || strings.TrimSpace(t.Name) == "" {
			return nil, fmt.Errorf("invalid tool at %d", i)
		}
		if names[t.Name] {
			return nil, fmt.Errorf("duplicate tool %q", t.Name)
		}
		names[t.Name] = true
		sc, err := t.ToJSONSchema()
		if err != nil {
			return nil, fmt.Errorf("tool %q: %w", t.Name, err)
		}
		params := json.RawMessage(`{"type":"object","properties":{}}`)
		if sc != nil {
			params, err = json.Marshal(sc)
			if err != nil {
				return nil, fmt.Errorf("tool %q: %w", t.Name, err)
			}
			if sc.Type != "object" && sc.Type != "" {
				return nil, fmt.Errorf("tool %q parameters must be an object", t.Name)
			}
		}
		if len(params) == 0 || params[0] != '{' || !json.Valid(params) {
			return nil, fmt.Errorf("tool %q parameters must be a JSON object", t.Name)
		}
		out = append(out, chatTool{Type: "function", Function: chatFunction{Name: t.Name, Description: t.Desc, Parameters: params}})
	}
	return out, nil
}

func toChatMessage(message *schema.Message) (chatMessage, error) {
	out := chatMessage{Role: string(message.Role), Name: message.Name}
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
			name, args := call.Function.Name, call.Function.Arguments
			if call.Type != "" && call.Type != "function" {
				return chatMessage{}, fmt.Errorf("unsupported tool type")
			}
			if strings.TrimSpace(call.ID) == "" || strings.TrimSpace(name) == "" {
				return chatMessage{}, fmt.Errorf("tool call ID and name are required")
			}
			if _, ok := ids[call.ID]; ok {
				return chatMessage{}, fmt.Errorf("duplicate tool call ID")
			}
			ids[call.ID] = struct{}{}
			out.ToolCalls = append(out.ToolCalls, chatToolCall{ID: call.ID, Type: "function", Function: chatFunctionCall{Name: name, Arguments: args}})
		}
	case "tool":
		if strings.TrimSpace(message.ToolCallID) == "" || len(message.ToolCalls) != 0 {
			return chatMessage{}, fmt.Errorf("invalid tool message")
		}
		out.ToolCallID = message.ToolCallID
		out.Content = &content
	default:
		return chatMessage{}, fmt.Errorf("unsupported message role")
	}
	return out, nil
}

func fromChatResponse(response chatResponse) (*schema.Message, error) {
	if len(response.Choices) != 1 {
		return nil, fmt.Errorf("expected exactly one choice, got %d", len(response.Choices))
	}
	choice := response.Choices[0]
	if choice.Index != 0 || choice.Message.Role != "assistant" {
		return nil, fmt.Errorf("invalid assistant choice")
	}
	finish := fromFinishReason(choice.FinishReason)
	msg := &schema.Message{Role: schema.Assistant, ReasoningContent: choice.Message.ReasoningContent}
	if choice.Message.Content != nil {
		msg.Content = *choice.Message.Content
	}
	if choice.Message.Refusal != nil && *choice.Message.Refusal != "" {
		finish = schema.FinishRefusal
		if msg.Content == "" {
			msg.Content = *choice.Message.Refusal
		}
	}
	switch finish {
	case schema.FinishToolCalls:
		if len(choice.Message.ToolCalls) == 0 {
			return nil, fmt.Errorf("tool_calls finish reason without tool calls")
		}

	case schema.FinishStop:
		if len(choice.Message.ToolCalls) != 0 {
			return nil, fmt.Errorf("stop finish reason with tool calls")
		}
		if choice.Message.Content == nil {
			return nil, fmt.Errorf("stop finish reason without content")
		}
	}
	ids := map[string]bool{}
	for i, c := range choice.Message.ToolCalls {
		if c.Type != "" && c.Type != "function" {
			return nil, fmt.Errorf("invalid function tool type")
		}
		if finish == schema.FinishToolCalls && (strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Function.Name) == "" || ids[c.ID]) {
			return nil, fmt.Errorf("invalid or duplicate function tool call")
		}
		ids[c.ID] = true
		index := i
		msg.ToolCalls = append(msg.ToolCalls, schema.ToolCall{Index: &index, ID: c.ID, Type: "function", Function: schema.FunctionCall{Name: c.Function.Name, Arguments: c.Function.Arguments}})
	}

	msg.ResponseMeta = &schema.ResponseMeta{FinishReason: string(finish), LogProbs: choice.LogProbs}
	if response.Usage != nil {
		u := fromChatUsage(*response.Usage)
		msg.ResponseMeta.Usage = &u
	}
	return msg, nil
}

func fromFinishReason(reason string) schema.FinishReason {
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

func fromChatUsage(usage chatUsage) schema.TokenUsage {
	out := schema.TokenUsage{PromptTokens: usage.PromptTokens, CompletionTokens: usage.CompletionTokens, TotalTokens: usage.PromptTokens + usage.CompletionTokens}
	if usage.TotalTokens != nil {
		out.TotalTokens = *usage.TotalTokens
	}
	if usage.PromptTokensDetails != nil {
		out.PromptTokenDetails.CachedTokens = usage.PromptTokensDetails.CachedTokens
		out.PromptTokenDetails.CacheWriteTokens = usage.PromptTokensDetails.CacheWriteTokens
	}
	if usage.CompletionTokensDetails != nil {
		out.CompletionTokensDetails.ReasoningTokens = usage.CompletionTokensDetails.ReasoningTokens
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

	return fromFinishReason(reason)
}
