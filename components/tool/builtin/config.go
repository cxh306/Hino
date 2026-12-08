package builtin

import (
	"context"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type ReadConfigInput struct {
	Path string `json:"path" jsonschema:"required,minLength=1,maxLength=1024"`
}

type ReadConfigOutput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func NewReadConfigTool(
	registry *structured.SchemaRegistry,
	root string,
) (tool.Tool, error) {
	absRoot, err := validateRoot(root)
	if err != nil {
		return nil, err
	}

	handler := func(
		ctx context.Context,
		input ReadConfigInput,
	) (ReadConfigOutput, error) {
		data, err := readBoundedFile(
			ctx,
			absRoot,
			input.Path,
			maxConfigBytes,
		)
		if err != nil {
			return ReadConfigOutput{}, err
		}

		return ReadConfigOutput{
			Path:    input.Path,
			Content: string(data),
		}, nil
	}

	return tool.NewGenericTool(
		registry,
		tool.Config{
			Name:         "read_config",
			Description:  "Read a permitted configuration file using a relative path",
			ParallelSafe: true,
			Capability:   schema.CapabilityRead,
		},
		handler,
	)
}
