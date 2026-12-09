package builtin

import (
	"context"
	"errors"
	"fmt"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type EditFileInput struct {
	Path      string `json:"path" jsonschema:"required,minLength=1,maxLength=1024"`
	OldString string `json:"old_string" jsonschema:"required,minLength=1,maxLength=65536"`
	NewString string `json:"new_string" jsonschema:"required,maxLength=65536"`
}

type EditFileOutput struct {
	Path         string `json:"path"`
	Replacements int    `json:"replacements"`
	BytesBefore  int    `json:"bytes_before"`
	BytesAfter   int    `json:"bytes_after"`
}

func NewEditFileTool(registry *structured.SchemaRegistry, workspace *Workspace) (tool.Tool, error) {
	if workspace == nil || workspace.root == "" {
		return nil, ErrInvalidWorkspace
	}
	return tool.NewGenericTool(registry, tool.Config{
		Name:         "edit_file",
		Description:  "Edit an existing UTF-8 workspace file by replacing exactly one occurrence of old_string with new_string (empty means delete). Read the current file first; copy exact text including whitespace and line endings. Relative path only; no symlinks or .git paths. Ambiguous or missing matches fail without writing. Each text is at most 64 KiB, file at most 4 MiB. Read the file again after a successful edit to verify it.",
		ParallelSafe: false,
		Capability:   schema.CapabilityWrite,
	}, func(ctx context.Context, input EditFileInput) (EditFileOutput, error) {
		result, err := workspace.EditFile(ctx, input.Path, input.OldString, input.NewString)
		// These errors prove that this call did not commit the target mutation.
		for _, known := range []error{ErrInvalidPath, ErrInvalidEditText, ErrEditNoChange, ErrEditNotFound, ErrEditAmbiguous, ErrEditSymlink, ErrEditChanged} {
			if errors.Is(err, known) {
				return result, fmt.Errorf("%w: %w", tool.ErrToolNotApplied, err)
			}
		}
		return result, err
	})
}
