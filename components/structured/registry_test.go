package structured

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	reflector "github.com/invopop/jsonschema"
	validator "github.com/santhosh-tekuri/jsonschema/v6"
)

type registryPortInput struct {
	Port int `json:"port" jsonschema:"required,minimum=1,maximum=65535"`
}

type registryLogInput struct {
	Path string `json:"path"`
}

// 用于统计实际 Schema 生成次数。
var schemaBuildCount atomic.Int64

type countedField string

func (countedField) JSONSchema() *reflector.Schema {
	schemaBuildCount.Add(1)

	return &reflector.Schema{
		Type: "string",
	}
}

type countedInput struct {
	Value countedField `json:"value"`
}

// 用于模拟 Schema 编译失败。
var failedBuildCount atomic.Int64

type invalidField string

func (invalidField) JSONSchema() *reflector.Schema {
	failedBuildCount.Add(1)

	return &reflector.Schema{
		Type: "invalid_type",
	}
}

type invalidInput struct {
	Value invalidField `json:"value"`
}

// 1. 正常获取 Schema。
func TestRegistryGet(t *testing.T) {
	registry := NewSchemaRegistry()

	raw, compiled, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	if !json.Valid(raw) {
		t.Fatal("invalid schema JSON")
	}

	if compiled == nil {
		t.Fatal("compiled schema is nil")
	}

	err = compiled.Validate(map[string]any{
		"port": 8090,
	})
	if err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}

	err = compiled.Validate(map[string]any{
		"port": 99999,
	})
	if err == nil {
		t.Fatal("invalid input should be rejected")
	}
}

// 2. 相同类型复用缓存。
func TestRegistryCache(t *testing.T) {
	registry := NewSchemaRegistry()

	raw1, compiled1, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	raw2, compiled2, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	if compiled1 != compiled2 {
		t.Fatal("compiled schema should be reused")
	}

	if !bytes.Equal(raw1, raw2) {
		t.Fatal("raw schema should be equal")
	}
}

// 3. 不同类型使用独立缓存。
func TestRegistryDifferentTypes(t *testing.T) {
	registry := NewSchemaRegistry()

	raw1, compiled1, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	raw2, compiled2, err := GetSchema[registryLogInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	if compiled1 == compiled2 {
		t.Fatal("different types share compiled schema")
	}

	if bytes.Equal(raw1, raw2) {
		t.Fatal("different types have identical raw schemas")
	}
}

// 4. 并发访问同一个类型。
func TestRegistryConcurrent(t *testing.T) {
	registry := NewSchemaRegistry()

	schemaBuildCount.Store(0)

	const workers = 100

	type result struct {
		raw      json.RawMessage
		compiled *validator.Schema
		err      error
	}

	results := make([]result, workers)

	var wg sync.WaitGroup

	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			// 让所有 Goroutine 尽可能同时访问缓存。
			<-start

			raw, compiled, err :=
				GetSchema[countedInput](registry)

			results[index] = result{
				raw:      raw,
				compiled: compiled,
				err:      err,
			}
		}(i)
	}

	close(start)
	wg.Wait()

	first := results[0]

	if first.err != nil {
		t.Fatal(first.err)
	}

	if first.compiled == nil {
		t.Fatal("compiled schema is nil")
	}

	if !json.Valid(first.raw) {
		t.Fatal("invalid raw schema")
	}

	for i, result := range results {
		if result.err != nil {
			t.Fatalf("worker %d: %v", i, result.err)
		}

		if result.compiled != first.compiled {
			t.Fatalf(
				"worker %d returned different compiled schema",
				i,
			)
		}

		if !bytes.Equal(result.raw, first.raw) {
			t.Fatalf(
				"worker %d returned different raw schema",
				i,
			)
		}
	}

	if got := schemaBuildCount.Load(); got != 1 {
		t.Fatalf(
			"schema generated %d times, want 1",
			got,
		)
	}
}

// 5. 外部修改 RawMessage 不污染缓存。
func TestRegistryIsolation(t *testing.T) {
	registry := NewSchemaRegistry()

	raw1, compiled1, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	expected := bytes.Clone(raw1)

	// 模拟外部调用者破坏返回的数据。
	raw1[0] = 'x'

	raw2, compiled2, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(raw2, expected) {
		t.Fatal("cached raw schema was modified")
	}

	if !json.Valid(raw2) {
		t.Fatal("cached raw schema is invalid")
	}

	if compiled1 != compiled2 {
		t.Fatal("compiled schema should still be reused")
	}
}

// 6. 非法 reflect.Type。
func TestRegistryInvalidType(t *testing.T) {
	registry := NewSchemaRegistry()

	_, _, err := registry.Get(nil)

	if err == nil {
		t.Fatal("expected error for nil type")
	}
}

// 7. 初始化失败后复用错误。
func TestRegistryCachedError(t *testing.T) {
	registry := NewSchemaRegistry()

	failedBuildCount.Store(0)

	const attempts = 10

	for i := 0; i < attempts; i++ {
		_, compiled, err := GetSchema[invalidInput](registry)

		if err == nil {
			t.Fatalf("attempt %d: expected error", i)
		}

		if compiled != nil {
			t.Fatalf(
				"attempt %d: expected nil compiled schema",
				i,
			)
		}
	}

	if got := failedBuildCount.Load(); got != 1 {
		t.Fatalf(
			"failed schema generated %d times, want 1",
			got,
		)
	}
}

// 8. 泛型入口与反射入口共享缓存。
func TestRegistryGenericAndReflect(t *testing.T) {
	registry := NewSchemaRegistry()

	raw1, compiled1, err := GetSchema[registryPortInput](registry)
	if err != nil {
		t.Fatal(err)
	}

	raw2, compiled2, err := registry.Get(
		reflect.TypeFor[registryPortInput](),
	)
	if err != nil {
		t.Fatal(err)
	}

	if compiled1 != compiled2 {
		t.Fatal("generic and reflect APIs should share cache")
	}

	if !bytes.Equal(raw1, raw2) {
		t.Fatal("raw schemas should be equal")
	}
}

// 9. 不同 Registry 实例相互独立。
func TestRegistryIndependentInstances(t *testing.T) {
	registry1 := NewSchemaRegistry()
	registry2 := NewSchemaRegistry()

	_, compiled1, err := GetSchema[registryPortInput](registry1)
	if err != nil {
		t.Fatal(err)
	}

	_, compiled2, err := GetSchema[registryPortInput](registry2)
	if err != nil {
		t.Fatal(err)
	}

	if compiled1 == compiled2 {
		t.Fatal("different registries should not share cache")
	}
}
