package builtin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type SearchCodeInput struct {
	Query      string `json:"query" jsonschema:"required,minLength=1,maxLength=256"`
	MaxResults int    `json:"max_results,omitempty" jsonschema:"minimum=1,maximum=100"`
}

// SearchCode finds matching lines using the same trusted workspace root as ReadFile.
func (w *Workspace) SearchCode(ctx context.Context, query string, maxResults int) (SearchCodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return SearchCodeOutput{}, err
	}
	if w == nil || w.root == "" {
		return SearchCodeOutput{}, ErrInvalidWorkspace
	}
	if _, err := validateSearch(query, maxResults); err != nil {
		return SearchCodeOutput{}, err
	}
	root, err := os.OpenRoot(w.root)
	if err != nil {
		return SearchCodeOutput{}, fmt.Errorf("open workspace: %w", err)
	}
	defer root.Close()
	return scanCode(ctx, root.FS(), func(ctx context.Context, path string, limit int64) ([]byte, error) {
		return readBoundedRootFile(ctx, root, filepath.FromSlash(path), limit)
	}, query, maxResults, defaultSearchLimits)
}

func NewSearchCodeTool(registry *structured.SchemaRegistry, workspace *Workspace) (tool.Tool, error) {
	if workspace == nil || workspace.root == "" {
		return nil, ErrInvalidWorkspace
	}
	return tool.NewGenericTool(registry, tool.Config{
		Name:         "search_code",
		Description:  "Find case-sensitive literal text (not regex) in workspace UTF-8 files. Returns relative paths, 1-based line numbers and bounded previews. Defaults to 20 matches; at most 100. Skips hidden paths, vendor, node_modules, symlinks, binary and oversized files. Results may be incomplete due to skips or scan limits; use read_file for exact source.",
		ParallelSafe: true,
		Capability:   schema.CapabilityRead,
	}, func(ctx context.Context, input SearchCodeInput) (SearchCodeOutput, error) {
		return workspace.SearchCode(ctx, input.Query, input.MaxResults)
	})
}
