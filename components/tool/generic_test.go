package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"hino/components/structured"
	"hino/schema"
)

type addInput struct {
	A int `json:"a" jsonschema:"required,minimum=0"`
	B int `json:"b" jsonschema:"required,minimum=0"`
}

type addOutput struct {
	Sum int `json:"sum"`
}

func addHandler(
	ctx context.Context,
	input addInput,
) (addOutput, error) {
	return addOutput{
		Sum: input.A + input.B,
	}, nil
}

func newAddTool(
	t *testing.T,
	handler Handler[addInput, addOutput],
) *GenericTool[addInput, addOutput] {

	t.Helper()

	tool, err := NewGenericTool(
		structured.NewSchemaRegistry(),
		Config{
			Name:         "add",
			Description:  "Calculate the sum of two integers",
			ParallelSafe: true,
		},
		handler,
	)
	if err != nil {
		t.Fatal(err)
	}

	return tool
}

// 1. 验证工具元数据。
func TestGenericToolInfo(t *testing.T) {
	tool := newAddTool(t, addHandler)

	info, _ := tool.Info(context.Background())

	if info.Name != "add" {
		t.Fatalf("unexpected name: %s", info.Name)
	}

	if info.Desc != "Calculate the sum of two integers" {
		t.Fatalf("unexpected description: %s", info.Desc)
	}

	if !info.ParallelSafe {
		t.Fatal("expected parallel safe")
	}

	if !json.Valid(toolSchemaJSON(t, *info)) {
		t.Fatal("invalid parameters schema")
	}

	var doc struct {
		Type       string                     `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
	}

	if err := json.Unmarshal(toolSchemaJSON(t, *info), &doc); err != nil {
		t.Fatal(err)
	}

	if doc.Type != "object" {
		t.Fatal("expected object schema")
	}

	for _, field := range []string{"a", "b"} {
		if _, ok := doc.Properties[field]; !ok {
			t.Fatalf("missing property: %s", field)
		}
	}
}

// 2. 正常执行工具。
func TestGenericToolExecute(t *testing.T) {
	tool := newAddTool(t, addHandler)

	got, err := tool.InvokableRun(
		context.Background(),
		`{"a":10,"b":20}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	if got != `{"sum":30}` {
		t.Fatalf("unexpected result: %s", got)
	}
}

// 3. 非法参数不能执行 Handler。
func TestGenericToolInvalidArguments(t *testing.T) {
	tests := []struct {
		name    string
		args    string
		wantErr error
	}{
		{
			"invalid_json",
			`{"a":}`,
			structured.ErrInvalidJSON,
		},
		{
			"empty",
			"",
			structured.ErrInvalidJSON,
		},
		{
			"wrong_type",
			`{"a":"hello","b":20}`,
			structured.ErrOutputValidation,
		},
		{
			"missing_required",
			`{"a":10}`,
			structured.ErrOutputValidation,
		},
		{
			"invalid_range",
			`{"a":-1,"b":20}`,
			structured.ErrOutputValidation,
		},
		{
			"additional_property",
			`{"a":10,"b":20,"c":30}`,
			structured.ErrOutputValidation,
		},
		{
			"null",
			`null`,
			structured.ErrOutputValidation,
		},
		{
			"trailing_data",
			`{"a":10,"b":20} {}`,
			structured.ErrInvalidJSON,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0

			tool := newAddTool(
				t,
				func(
					ctx context.Context,
					input addInput,
				) (addOutput, error) {
					calls++
					return addHandler(ctx, input)
				},
			)

			got, err := tool.InvokableRun(
				context.Background(),
				tt.args,
			)

			if !errors.Is(err, ErrInvalidArguments) {
				t.Fatalf("unexpected error: %v", err)
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"err=%v, want=%v",
					err, tt.wantErr,
				)
			}

			if calls != 0 {
				t.Fatal("handler must not execute")
			}

			if got != "" {
				t.Fatal("expected empty output on error")
			}
		})
	}
}

// 4. 保留 Handler 的原始错误。
func TestGenericToolHandlerError(t *testing.T) {
	handlerErr := errors.New("business operation failed")

	tool := newAddTool(
		t,
		func(
			ctx context.Context,
			input addInput,
		) (addOutput, error) {
			return addOutput{}, handlerErr
		},
	)

	got, err := tool.InvokableRun(
		context.Background(),
		`{"a":10,"b":20}`,
	)

	if !errors.Is(err, ErrToolExecution) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, handlerErr) {
		t.Fatal("original handler error was lost")
	}

	if got != "" {
		t.Fatal("expected empty output")
	}
}

// 5. 输出序列化失败。
func TestGenericToolEncodeError(t *testing.T) {
	// Channel 无法被 json.Marshal 序列化。
	handler := func(
		ctx context.Context,
		input addInput,
	) (chan int, error) {
		return make(chan int), nil
	}

	tool, err := NewGenericTool(
		structured.NewSchemaRegistry(),
		Config{
			Name:        "invalid_output",
			Description: "Return an unsupported output type",
		},
		handler,
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := tool.InvokableRun(
		context.Background(),
		`{"a":10,"b":20}`,
	)

	if !errors.Is(err, ErrOutputEncode) {
		t.Fatalf("unexpected error: %v", err)
	}

	var encodeErr *json.UnsupportedTypeError

	if !errors.As(err, &encodeErr) {
		t.Fatal("original encode error was lost")
	}

	if got != "" {
		t.Fatal("expected empty output")
	}
}

// 6. 执行前 Context 已取消。
func TestGenericToolCanceled(t *testing.T) {
	calls := 0

	tool := newAddTool(
		t,
		func(
			ctx context.Context,
			input addInput,
		) (addOutput, error) {
			calls++
			return addHandler(ctx, input)
		},
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := tool.InvokableRun(
		ctx,
		`{"a":10,"b":20}`,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if calls != 0 {
		t.Fatal("handler should not execute")
	}
}

// 7. Handler 执行期间 Context 被取消。
func TestGenericToolCanceledDuringExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tool := newAddTool(
		t,
		func(
			handlerCtx context.Context,
			input addInput,
		) (addOutput, error) {
			cancel()

			return addOutput{
				Sum: input.A + input.B,
			}, handlerCtx.Err()
		},
	)

	_, err := tool.InvokableRun(
		ctx,
		`{"a":10,"b":20}`,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 8. 验证 ToolInfo 数据隔离。
func TestGenericToolInfoIsolation(t *testing.T) {
	tool := newAddTool(t, addHandler)

	info1, _ := tool.Info(context.Background())

	expected := toolSchemaJSON(t, *info1)

	info1.Name = "modified"
	info1.Desc = "modified"
	info1.ParallelSafe = false
	info1.ParamsOneOf = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"changed": {Type: schema.String}})

	info2, _ := tool.Info(context.Background())

	if info2.Name != "add" {
		t.Fatal("tool name was modified")
	}

	if info2.Desc != "Calculate the sum of two integers" {
		t.Fatal("tool description was modified")
	}

	if !info2.ParallelSafe {
		t.Fatal("parallel safe was modified")
	}

	if !bytes.Equal(toolSchemaJSON(t, *info2), expected) {
		t.Fatal("parameters schema was modified")
	}

	if !json.Valid(toolSchemaJSON(t, *info2)) {
		t.Fatal("parameters schema is invalid")
	}
}

// 9. 非法构造参数。
func TestNewGenericToolInvalidConfig(t *testing.T) {
	registry := structured.NewSchemaRegistry()

	tests := []struct {
		name     string
		registry *structured.SchemaRegistry
		config   Config
		handler  Handler[addInput, addOutput]
	}{
		{
			name:     "nil_registry",
			registry: nil,
			config: Config{
				Name:        "add",
				Description: "Add integers",
			},
			handler: addHandler,
		},
		{
			name:     "nil_handler",
			registry: registry,
			config: Config{
				Name:        "add",
				Description: "Add integers",
			},
		},
		{
			name:     "empty_name",
			registry: registry,
			config: Config{
				Description: "Add integers",
			},
			handler: addHandler,
		},
		{
			name:     "invalid_name",
			registry: registry,
			config: Config{
				Name:        "add numbers",
				Description: "Add integers",
			},
			handler: addHandler,
		},
		{
			name:     "empty_description",
			registry: registry,
			config: Config{
				Name:        "add",
				Description: "   ",
			},
			handler: addHandler,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewGenericTool(
				tt.registry,
				tt.config,
				tt.handler,
			)

			if !errors.Is(err, ErrInvalidConfig) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// 10. 不允许非 Object 类型作为工具输入。
func TestNewGenericToolNonObjectInput(t *testing.T) {
	handler := func(
		ctx context.Context,
		input int,
	) (int, error) {
		return input * 2, nil
	}

	_, err := NewGenericTool(
		structured.NewSchemaRegistry(),
		Config{
			Name:        "double",
			Description: "Double a number",
		},
		handler,
	)

	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func toolSchemaJSON(t *testing.T, info schema.ToolInfo) []byte {
	t.Helper()
	sc, err := info.ToJSONSchema()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(sc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
