package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"hino/schema"
)

type registryMockTool struct {
	info schema.ToolInfo
}

func (t *registryMockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	return &t.info, nil
}

func (t *registryMockTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...Option) (string, error) {
	return `{"success":true}`, nil
}

func newRegistryMockTool(name string) *registryMockTool {
	return &registryMockTool{
		info: schema.ToolInfo{
			Name:         name,
			Desc:         "Mock tool for testing",
			ParamsOneOf:  schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
			ParallelSafe: true,
		},
	}
}

// 1. 正常注册工具。
func TestRegistryRegister(t *testing.T) {
	registry := NewRegistry()

	err := registry.Register(context.Background(),
		newRegistryMockTool("query_port"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if registry.Len() != 1 {
		t.Fatalf("len=%d, want 1", registry.Len())
	}
}

// 2. 正确获取工具实例。
func TestRegistryGet(t *testing.T) {
	registry := NewRegistry()

	expected := newRegistryMockTool("query_port")

	if err := registry.Register(context.Background(), expected); err != nil {
		t.Fatal(err)
	}

	got, ok := registry.Get("query_port")

	if !ok {
		t.Fatal("tool not found")
	}

	if got != expected {
		t.Fatal("unexpected tool instance")
	}
}

// 3. 查询不存在的工具。
func TestRegistryGetNotFound(t *testing.T) {
	registry := NewRegistry()

	got, ok := registry.Get("unknown")

	if ok || got != nil {
		t.Fatal("expected tool not found")
	}
}

// 4. 不允许重复注册，也不允许覆盖原工具。
func TestRegistryDuplicate(t *testing.T) {
	registry := NewRegistry()

	first := newRegistryMockTool("query_port")
	second := newRegistryMockTool("query_port")

	if err := registry.Register(context.Background(), first); err != nil {
		t.Fatal(err)
	}

	err := registry.Register(context.Background(), second)

	if !errors.Is(err, ErrDuplicateTool) {
		t.Fatalf("unexpected error: %v", err)
	}

	if registry.Len() != 1 {
		t.Fatal("unexpected registry size")
	}

	got, _ := registry.Get("query_port")

	if got != first {
		t.Fatal("original tool was overwritten")
	}
}

// 5. 拒绝 nil 和 typed nil。
func TestRegistryNilTool(t *testing.T) {
	registry := NewRegistry()

	var typedNil *registryMockTool

	tests := []struct {
		name string
		tool InvokableTool
	}{
		{"nil", nil},
		{"typed_nil", typedNil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := registry.Register(context.Background(), tt.tool)

			if !errors.Is(err, ErrNilTool) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	if registry.Len() != 0 {
		t.Fatal("nil tool should not be registered")
	}
}

// 6. 拒绝非法工具名称。
func TestRegistryInvalidName(t *testing.T) {
	registry := NewRegistry()

	names := []string{
		"",
		"query port",
		"query.port",
	}

	for _, name := range names {
		err := registry.Register(
			context.Background(),
			newRegistryMockTool(name),
		)

		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("name=%q, err=%v", name, err)
		}
	}

	if registry.Len() != 0 {
		t.Fatal("invalid tools should not be registered")
	}
}

// 7. 正确导出工具定义。
func TestRegistryInfos(t *testing.T) {
	registry := NewRegistry()

	tool := newRegistryMockTool("query_port")

	if err := registry.Register(context.Background(), tool); err != nil {
		t.Fatal(err)
	}

	infos, _ := registry.Infos(context.Background())

	if len(infos) != 1 {
		t.Fatalf("infos length=%d, want 1", len(infos))
	}
	q, _ := tool.Info(context.Background())
	if !reflect.DeepEqual(infos[0], *q) {
		t.Fatalf("unexpected info: %+v", infos[0])
	}
}

// 8. 工具定义必须按照名称排序。
func TestRegistryInfosOrder(t *testing.T) {
	registry := NewRegistry()

	names := []string{
		"read_log",
		"query_port",
		"read_config",
	}

	for _, name := range names {
		if err := registry.Register(context.Background(),
			newRegistryMockTool(name),
		); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{
		"query_port",
		"read_config",
		"read_log",
	}

	for i := 0; i < 100; i++ {
		infos, _ := registry.Infos(context.Background())

		got := make([]string, 0, len(infos))

		for _, info := range infos {
			got = append(got, info.Name)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got=%v, want=%v", got, want)
		}
	}
}

// 9. 修改返回的工具定义不能污染原工具。
func TestRegistryInfosIsolation(t *testing.T) {
	registry := NewRegistry()

	tool := newRegistryMockTool("query_port")

	if err := registry.Register(context.Background(), tool); err != nil {
		t.Fatal(err)
	}
	q, _ := tool.Info(context.Background())
	expected := toolSchemaJSON(t, *q)

	infos, _ := registry.Infos(context.Background())

	infos[0].Name = "modified"
	infos[0].ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"changed": {Type: schema.String}})

	again, _ := registry.Infos(context.Background())

	if again[0].Name != "query_port" {
		t.Fatal("tool name was modified")
	}

	if !bytes.Equal(toolSchemaJSON(t, again[0]), expected) {
		t.Fatal("tool parameters were modified")
	}
	q, _ = tool.Info(context.Background())
	if !bytes.Equal(toolSchemaJSON(t, *q), expected) {
		t.Fatal("original tool was modified")
	}
}

// 10. 并发注册不同工具，同时执行读取操作。
func TestRegistryConcurrent(t *testing.T) {
	registry := NewRegistry()

	const workers = 100

	var wg sync.WaitGroup

	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			name := fmt.Sprintf("tool_%d", index)

			err := registry.Register(context.Background(),
				newRegistryMockTool(name),
			)
			if err != nil {
				t.Errorf("register %s: %v", name, err)
				return
			}

			got, ok := registry.Get(name)
			p, _ := got.Info(context.Background())
			if !ok || p.Name != name {
				t.Errorf("tool %s not found", name)
			}

			// 与其他 Goroutine 的 Register 并发执行。
			registry.Infos(context.Background())
			registry.Len()

		}(i)
	}

	close(start)
	wg.Wait()

	if registry.Len() != workers {
		t.Fatalf(
			"len=%d, want=%d",
			registry.Len(),
			workers,
		)
	}
	q, _ := registry.Infos(context.Background())
	if len(q) != workers {
		t.Fatal("unexpected number of tool definitions")
	}
}

// 11. 并发注册同名工具，只允许一个成功。
func TestRegistryConcurrentDuplicate(t *testing.T) {
	registry := NewRegistry()

	const workers = 100

	var (
		wg             sync.WaitGroup
		successCount   atomic.Int64
		duplicateCount atomic.Int64
	)

	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			err := registry.Register(context.Background(),
				newRegistryMockTool("query_port"),
			)

			switch {
			case err == nil:
				successCount.Add(1)

			case errors.Is(err, ErrDuplicateTool):
				duplicateCount.Add(1)

			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}

	close(start)
	wg.Wait()

	if got := successCount.Load(); got != 1 {
		t.Fatalf("success=%d, want 1", got)
	}

	if got := duplicateCount.Load(); got != workers-1 {
		t.Fatalf(
			"duplicate=%d, want=%d",
			got,
			workers-1,
		)
	}

	if registry.Len() != 1 {
		t.Fatal("expected exactly one registered tool")
	}
}

// 12. Registry 的零值可以直接使用。
func TestRegistryZeroValue(t *testing.T) {
	var registry Registry

	if registry.Len() != 0 {
		t.Fatal("expected empty registry")
	}

	err := registry.Register(context.Background(),
		newRegistryMockTool("query_port"),
	)
	if err != nil {
		t.Fatal(err)
	}

	if registry.Len() != 1 {
		t.Fatal("expected one registered tool")
	}
}

func toolSchemaJSON(
	t *testing.T,
	info schema.ToolInfo,
) []byte {
	t.Helper()

	sc, err := info.ToJSONSchema()
	if err != nil {
		t.Fatal(err)
	}

	raw, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}
