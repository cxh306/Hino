package builtin

import (
	"context"
	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type ReadFileInput struct {
	Path      string `json:"path" jsonschema:"required,minLength=1,maxLength=1024"`
	StartLine int    `json:"start_line,omitempty" jsonschema:"minimum=1"`
	EndLine   int    `json:"end_line,omitempty" jsonschema:"minimum=1"`
}

func NewReadFileTool(registry *structured.SchemaRegistry, workspace *Workspace) (tool.Tool, error) {
	if workspace == nil || workspace.root == "" {
		return nil, ErrInvalidWorkspace
	}
	return tool.NewGenericTool(registry, tool.Config{
		Name:         "read_file",
		Description:  "Read UTF-8 source in the workspace using a relative path; optional 1-based inclusive start_line and end_line. Defaults to the first 200 lines from start_line; returns exact text, actual range, total_lines and has_more. At most 200 lines and 64 KiB per call; files at most 4 MiB. Request fewer lines if needed.",
		ParallelSafe: true,
		Capability:   schema.CapabilityRead,
	}, func(ctx context.Context, input ReadFileInput) (ReadFileOutput, error) {
		return workspace.ReadFile(ctx, input.Path, input.StartLine, input.EndLine)
	})
}
