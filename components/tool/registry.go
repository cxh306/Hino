package tool

import (
	"fmt"
	"maps"
	"reflect"
	"sort"
	"sync"

	"hino/schema"
)

type Registry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

func NewRegistry() *Registry {
	return &Registry{
		tools: make(map[string]Tool),
	}
}

// Register 注册工具，不允许重复名称。
func (r *Registry) Register(t Tool) error {
	if isNilTool(t) {
		return ErrNilTool
	}

	// 在加锁前调用外部工具方法。
	info := t.Info()

	if !toolNamePattern.MatchString(info.Name) {
		return fmt.Errorf(
			"%w: invalid tool name %q",
			ErrInvalidConfig,
			info.Name,
		)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// 检查重复名称与写入必须在同一个临界区。
	if _, exists := r.tools[info.Name]; exists {
		return fmt.Errorf(
			"%w: %s",
			ErrDuplicateTool,
			info.Name,
		)
	}

	// 同时支持 Registry 的零值使用。
	if r.tools == nil {
		r.tools = make(map[string]Tool)
	}

	r.tools[info.Name] = t

	return nil
}

// Clone 复制注册表，不复制 Tool 实例。Tool 实例仍需满足原有并发约束。
func (r *Registry) Clone() *Registry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return &Registry{tools: maps.Clone(r.tools)}
}

// Get 根据名称查找工具。
func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	t, ok := r.tools[name]

	return t, ok
}

// Len 返回已注册工具数量。
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.tools)
}

// Infos 返回按名称排序的工具定义快照。
func (r *Registry) Infos() []schema.ToolInfo {
	tools := r.snapshot()

	infos := make([]schema.ToolInfo, 0, len(tools))

	// 不持有 Registry 的锁调用 Tool.Info。
	for _, t := range tools {
		infos = append(infos, t.Info().Clone())
	}

	sort.Slice(infos, func(i, j int) bool {
		return infos[i].Name < infos[j].Name
	})

	return infos
}

// snapshot 复制当前已注册的工具集合。
func (r *Registry) snapshot() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tools := make([]Tool, 0, len(r.tools))

	for _, t := range r.tools {
		tools = append(tools, t)
	}

	return tools
}

// isNilTool 同时检查普通 nil 和 typed nil。
func isNilTool(t Tool) bool {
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
