package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	validator "github.com/santhosh-tekuri/jsonschema/v6"

	"hino/components/mcp"
	"hino/components/structured"
	"hino/schema"
)

// MCPTool adapts a discovered remote tool to Hino's existing Tool interface.
// Remote tool annotations are not used to infer concurrency safety.
type MCPTool struct {
	client     *mcp.Client
	remoteName string
	info       schema.ToolInfo
	compiled   *validator.Schema
}

var _ Tool = (*MCPTool)(nil)

// DiscoverMCPTools only exposes the names explicitly allowed by the user.
// It builds a complete list before registration; failure aborts agent bootstrap.
func DiscoverMCPTools(ctx context.Context, client *mcp.Client, allow []string) ([]Tool, error) {
	if client == nil || len(allow) == 0 {
		return nil, fmt.Errorf("%w: MCP client and tool allowlist are required", ErrInvalidConfig)
	}
	definitions, err := client.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]mcp.ToolDefinition, len(definitions))
	for _, d := range definitions {
		byName[d.Name] = d
	}
	tools := make([]Tool, 0, len(allow))
	seen := make(map[string]bool)
	for _, name := range allow {
		if seen[name] {
			return nil, fmt.Errorf("%w: MCP tool %q", ErrDuplicateTool, name)
		}
		seen[name] = true
		d, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("MCP tool %q was not discovered", name)
		}
		t, err := newMCPTool(client, d)
		if err != nil {
			return nil, fmt.Errorf("adapt MCP tool %q: %w", name, err)
		}
		tools = append(tools, t)
	}
	return tools, nil
}

func newMCPTool(client *mcp.Client, d mcp.ToolDefinition) (*MCPTool, error) {
	localName := "mcp_" + d.Name
	if !toolNamePattern.MatchString(localName) {
		return nil, fmt.Errorf("%w: invalid local MCP tool name", ErrInvalidConfig)
	}
	if d.Execution.TaskSupport != "" && d.Execution.TaskSupport != "forbidden" && d.Execution.TaskSupport != "optional" {
		return nil, fmt.Errorf("%w: task-augmented tool execution", mcp.ErrUnsupported)
	}
	var doc map[string]any
	if err := json.Unmarshal(d.InputSchema, &doc); err != nil {
		return nil, fmt.Errorf("invalid MCP input schema: %w", err)
	}
	if doc == nil || doc["type"] != "object" {
		return nil, fmt.Errorf("%w: MCP input schema must be a JSON object schema", ErrInvalidConfig)
	}
	if err := checkMCPSchema(doc); err != nil {
		return nil, err
	}
	compiled, err := structured.CompileSchema(d.InputSchema)
	if err != nil {
		return nil, err
	}
	description := strings.TrimSpace(d.Description)
	if description == "" {
		description = "MCP tool " + d.Name
	}
	return &MCPTool{client: client, remoteName: d.Name, info: schema.ToolInfo{Name: localName, Description: description, Parameters: d.InputSchema, ParallelSafe: false}.Clone(), compiled: compiled}, nil
}

// Do not let an external schema trigger remote resource resolution by the compiler.
// The teaching profile supports the default 2020-12 dialect and local JSON-pointer refs only.
func checkMCPSchema(value any) error {
	switch node := value.(type) {
	case map[string]any:
		for k, v := range node {
			switch k {
			case "$id", "$dynamicRef", "$recursiveRef", "$vocabulary":
				return fmt.Errorf("%w: MCP schema keyword %s", mcp.ErrUnsupported, k)
			case "$schema":
				if v != "https://json-schema.org/draft/2020-12/schema" {
					return fmt.Errorf("%w: MCP schema dialect", mcp.ErrUnsupported)
				}
			case "$ref":
				ref, ok := v.(string)
				if !ok || (ref != "#" && !strings.HasPrefix(ref, "#/")) {
					return fmt.Errorf("%w: non-local MCP schema reference", mcp.ErrUnsupported)
				}
			}
			if err := checkMCPSchema(v); err != nil {
				return err
			}
		}
	case []any:
		for _, v := range node {
			if err := checkMCPSchema(v); err != nil {
				return err
			}
		}
	}
	return nil
}

func (t *MCPTool) Info() schema.ToolInfo { return t.info.Clone() }

func (t *MCPTool) Execute(ctx context.Context, arguments string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// Use the discovered JSON Schema rather than reflecting a locally declared Go struct.
	// RawMessage preserves JSON numbers instead of converting them through float64.
	input, err := structured.ParseOutput[json.RawMessage](arguments, t.compiled)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidArguments, err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	result, err := t.client.CallTool(ctx, t.remoteName, input)
	if err != nil {
		return "", err
	}
	if result.IsError {
		return "", mcpExecutionError(result.Text)
	}
	return result.Text, nil
}

type mcpExecutionError string

func (e mcpExecutionError) Error() string { return "MCP tool reported an execution error" }
func (e mcpExecutionError) ToolFeedback() string {
	feedback := []rune(string(e))
	if len(feedback) > 1000 {
		feedback = feedback[:1000]
	}
	if len(feedback) == 0 {
		return e.Error()
	}
	return e.Error() + ": " + string(feedback)
}
