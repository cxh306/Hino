package builtin

import (
	"context"
	"errors"
	"fmt"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type WriteFileInput struct {
	Path    string `json:"path" jsonschema:"required,minLength=1,maxLength=1024"`
	Content string `json:"content" jsonschema:"required,maxLength=65536"`
}

type WriteFileOutput struct {
	Path         string `json:"path"`
	BytesWritten int    `json:"bytes_written"`
	Created      bool   `json:"created"`
}

func NewWriteFileTool(registry *structured.SchemaRegistry, workspace *Workspace) (tool.Tool, error) {
	if workspace == nil || workspace.root == "" {
		return nil, ErrInvalidWorkspace
	}
	return tool.NewGenericTool(registry, tool.Config{
		Name:         "write_file",
		Description:  "Create a new UTF-8 workspace file, including an empty file. Relative path only; parent directory must already exist; no symlink parents or .git paths. Content at most 64 KiB (bytes), no NUL. Never overwrites an existing path; use edit_file for existing source files only when requested. Re-read after success to verify content.",
		ParallelSafe: false,
		Capability:   schema.CapabilityWrite,
	}, func(ctx context.Context, input WriteFileInput) (WriteFileOutput, error) {
		result, err := workspace.WriteFile(ctx, input.Path, input.Content)
		for _, known := range []error{ErrInvalidPath, ErrInvalidWriteText, ErrWriteExists, ErrWriteParentMissing, ErrEditSymlink} {
			if errors.Is(err, known) {
				return result, fmt.Errorf("%w: %w", tool.ErrToolNotApplied, err)
			}
		}
		return result, err
	})
}
