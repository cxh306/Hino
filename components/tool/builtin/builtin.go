package builtin

import (
	"fmt"

	"hino/components/structured"
	"hino/components/tool"
)

type Config struct {
	ConfigRoot string
	LogRoot    string
}

func NewTools(
	registry *structured.SchemaRegistry,
	config Config,
) ([]tool.InvokableTool, error) {
	if registry == nil {
		return nil, fmt.Errorf("schema registry is required")
	}

	portTool, err := NewQueryPortTool(registry)
	if err != nil {
		return nil, fmt.Errorf("create query_port: %w", err)
	}

	configTool, err := NewReadConfigTool(
		registry,
		config.ConfigRoot,
	)
	if err != nil {
		return nil, fmt.Errorf("create read_config: %w", err)
	}

	logTool, err := NewReadLogTool(
		registry,
		config.LogRoot,
	)
	if err != nil {
		return nil, fmt.Errorf("create read_log: %w", err)
	}

	return []tool.InvokableTool{
		portTool,
		configTool,
		logTool,
	}, nil
}
