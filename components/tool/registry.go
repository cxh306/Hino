package tool

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"sync"

	"hino/schema"
)

var toolNamePattern = regexp.MustCompile(
	`^[a-zA-Z0-9_-]{1,64}$`,
)

func ValidToolName(name string) bool {
	return toolNamePattern.MatchString(name)
}

type Registry struct {
	mu    sync.RWMutex
	tools map[string]InvokableTool
}

func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]InvokableTool),
	}
}

func (r *Registry) Register(
	ctx context.Context,
	t InvokableTool,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if isNilTool(t) {
		return ErrNilTool
	}

	info, err := t.Info(ctx)

	if err != nil {
		return fmt.Errorf("get tool info: %w", err)
	}

	if info == nil {
		return fmt.Errorf(
			"%w: nil tool info",
			ErrInvalidConfig,
		)
	}

	if !toolNamePattern.MatchString(info.Name) {
		return fmt.Errorf(
			"%w: invalid tool name %q",
			ErrInvalidConfig,
			info.Name,
		)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.tools[info.Name]; exists {
		return fmt.Errorf(
			"%w: %s",
			ErrDuplicateTool,
			info.Name,
		)
	}

	if r.tools == nil {
		r.tools = make(map[string]InvokableTool)
	}

	r.tools[info.Name] = t

	return nil
}

func (r *Registry) Get(
	name string,
) (InvokableTool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	t, ok := r.tools[name]

	return t, ok
}

func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.tools)
}

func (r *Registry) Infos(
	ctx context.Context,
) ([]schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tools := r.snapshot()

	infos := make(
		[]schema.ToolInfo, 0, len(tools),
	)

	for _, t := range tools {
		info, err := t.Info(ctx)

		if err != nil {
			return nil, fmt.Errorf(
				"get tool info: %w", err,
			)
		}

		if info == nil {
			return nil, fmt.Errorf(
				"%w: nil tool info",
				ErrInvalidConfig,
			)
		}

		infos = append(infos, info.Clone())
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].Name < infos[j].Name
	})

	return infos, nil
}

func (r *Registry) snapshot() []InvokableTool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make(
		[]InvokableTool, 0, len(r.tools),
	)

	for _, t := range r.tools {
		tools = append(tools, t)
	}

	return tools
}

func isNilTool(t BaseTool) bool {
	if t == nil {
		return true
	}

	v := reflect.ValueOf(t)

	switch v.Kind() {
	case reflect.Pointer,
		reflect.Interface,
		reflect.Map,
		reflect.Slice,
		reflect.Func,
		reflect.Chan:
		return v.IsNil()

	default:
		return false
	}
}
