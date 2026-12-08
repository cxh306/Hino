package builtin

import (
	"context"
	"strings"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type ReadLogInput struct {
	Path  string `json:"path" jsonschema:"required,minLength=1,maxLength=1024"`
	Lines int    `json:"lines" jsonschema:"required,minimum=1,maximum=200"`
}

type ReadLogOutput struct {
	Path    string `json:"path"`
	Lines   int    `json:"lines"`
	Content string `json:"content"`
}

func NewReadLogTool(
	registry *structured.SchemaRegistry,
	root string,
) (tool.Tool, error) {
	absRoot, err := validateRoot(root)
	if err != nil {
		return nil, err
	}

	handler := func(
		ctx context.Context,
		input ReadLogInput,
	) (ReadLogOutput, error) {
		data, err := readBoundedFile(
			ctx,
			absRoot,
			input.Path,
			maxLogBytes,
		)
		if err != nil {
			return ReadLogOutput{}, err
		}

		content, actualLines := tailLines(
			string(data),
			input.Lines,
		)

		if len(content) > maxLogOutput {
			return ReadLogOutput{}, ErrLogOutputTooLarge
		}

		return ReadLogOutput{
			Path:    input.Path,
			Lines:   actualLines,
			Content: content,
		}, nil
	}

	return tool.NewGenericTool(
		registry,
		tool.Config{
			Name:         "read_log",
			Description:  "Read the last 1 to 200 lines of a permitted log file",
			ParallelSafe: true,
			Capability:   schema.CapabilityRead,
		},
		handler,
	)
}

// tailLines 返回最后 n 行及实际行数。
func tailLines(content string, n int) (string, int) {
	if content == "" || n <= 0 {
		return "", 0
	}

	// 兼容 Windows CRLF 日志。
	content = strings.ReplaceAll(content, "\r\n", "\n")

	// 文件末尾的换行符不代表额外的一行。
	content = strings.TrimSuffix(content, "\n")

	lines := strings.Split(content, "\n")

	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	return strings.Join(lines, "\n"), len(lines)
}
