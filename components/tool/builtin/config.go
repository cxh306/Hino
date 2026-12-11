package builtin

import (
	"context"
	"hino/components/tool/utils"

	"hino/components/structured"
	"hino/components/tool"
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
) (tool.InvokableTool, error) {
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

	return utils.InferTool(
		registry,
		"read_config",
		"Read a permitted configuration file using a relative path",
		handler,
		utils.WithParallelSafe(true),
	)
}
