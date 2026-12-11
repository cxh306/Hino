package schema

type RoleType string

const (
	Assistant RoleType = "assistant"
	User      RoleType = "user"
	System    RoleType = "system"
	Tool      RoleType = "tool"
)

// TODO(L3): remove legacy aliases.
type Role = RoleType

const (
	RoleSystem    = System
	RoleUser      = User
	RoleAssistant = Assistant
	RoleTool      = Tool
)

type Message struct {
	Role             RoleType       `json:"role"`
	Content          string         `json:"content"`
	Name             string         `json:"name,omitempty"`
	ToolCalls        []ToolCall     `json:"tool_calls,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
	ToolName         string         `json:"tool_name,omitempty"`
	ResponseMeta     *ResponseMeta  `json:"response_meta,omitempty"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	Extra            map[string]any `json:"extra,omitempty"`

	// Hino legacy field.
	IsError bool `json:"is_error,omitempty"`
}

type FunctionCall struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type ToolCall struct {
	Index    *int           `json:"index,omitempty"`
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Function FunctionCall   `json:"function"`
	Extra    map[string]any `json:"extra,omitempty"`

	// TODO(L3): remove legacy fields.
	Name      string `json:"Name,omitempty"`
	Arguments string `json:"Arguments,omitempty"`
}

func SystemMessage(content string) Message {
	return Message{
		Role:    RoleSystem,
		Content: content,
	}
}

func UserMessage(content string) Message {
	return Message{
		Role:    RoleUser,
		Content: content,
	}
}

func AssistantMessage(
	content string,
	toolCalls ...ToolCall,
) Message {
	return Message{
		Role:      Assistant,
		Content:   content,
		ToolCalls: toolCalls,
	}
}

func ToolMessage(result ToolResult) Message {
	return Message{
		Role:       Tool,
		Content:    result.Content,
		ToolCallID: result.CallID,
		ToolName:   result.Name,
		IsError:    result.IsError,
	}
}
