package compose

import (
	"context"
	"fmt"

	"hino/components/tool"
	"hino/schema"
)

type ToolsNodeConfig struct {
	Tools          []tool.InvokableTool
	ExecutorConfig tool.ExecutorConfig
}

type ToolsNode struct {
	registry *tool.Registry
	executor *tool.Executor
}

func NewToolNode(
	ctx context.Context,
	config *ToolsNodeConfig,
) (*ToolsNode, error) {
	if config == nil {
		return nil, fmt.Errorf(
			"tools node config must not be nil",
		)
	}

	registry := tool.NewRegistry()

	for i, t := range config.Tools {
		if err := registry.Register(ctx, t); err != nil {
			return nil, fmt.Errorf(
				"register tool at index %d: %w",
				i,
				err,
			)
		}
	}

	executor, err := tool.NewExecutor(
		registry,
		config.ExecutorConfig,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"create tool executor: %w",
			err,
		)
	}

	return &ToolsNode{
		registry: registry,
		executor: executor,
	}, nil
}

// ToolInfos returns the metadata for the same tools used by the executor.
func (n *ToolsNode) ToolInfos(ctx context.Context) ([]*schema.ToolInfo, error) {
	if n == nil || n.registry == nil {
		return nil, fmt.Errorf("tools node is not initialized")
	}
	infos, err := n.registry.Infos(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]*schema.ToolInfo, len(infos))
	for i := range infos {
		result[i] = &infos[i]
	}
	return result, nil
}

func (n *ToolsNode) Invoke(
	ctx context.Context,
	input *schema.Message,
) ([]*schema.Message, error) {
	if n == nil || n.executor == nil {
		return nil, fmt.Errorf(
			"tools node is not initialized",
		)
	}

	if input == nil {
		return nil, fmt.Errorf(
			"input message must not be nil",
		)
	}

	if input.Role != schema.Assistant {
		return nil, fmt.Errorf(
			"expected assistant message, got %s",
			input.Role,
		)
	}

	if len(input.ToolCalls) == 0 {
		return nil, fmt.Errorf(
			"no tool calls found in input message",
		)
	}

	results, err := n.executor.Execute(
		ctx,
		input.ToolCalls,
	)

	if err != nil {
		return nil, err
	}

	messages := make(
		[]*schema.Message,
		0,
		len(results),
	)

	for _, result := range results {
		messages = append(
			messages,
			schema.ToolMessage(
				result.Content,
				result.CallID,
				schema.WithToolName(result.Name),
			),
		)
	}

	return messages, nil
}
