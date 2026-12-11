package builtin

import (
	"fmt"

	"hino/components/tool"
)

type Config struct {
	ConfigRoot string
	LogRoot    string
}

func NewTools(
	config Config,
) ([]tool.InvokableTool, error) {

	portTool, err := NewQueryPortTool()
	if err != nil {
		return nil, fmt.Errorf("create query_port: %w", err)
	}

	configTool, err := NewReadConfigTool(
		config.ConfigRoot,
	)
	if err != nil {
		return nil, fmt.Errorf("create read_config: %w", err)
	}

	logTool, err := NewReadLogTool(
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
