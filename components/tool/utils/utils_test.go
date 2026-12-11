package utils

import (
	"context"
	"errors"
	"io"
	"testing"

	"hino/components/structured"
	"hino/components/tool"
	"hino/schema"
)

type runOptions struct {
	Offset int
}

func withOffset(offset int) tool.Option {
	return tool.WrapImplSpecificOptFn(
		func(o *runOptions) {
			o.Offset = offset
		},
	)
}

func explicitInfo() *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: "add",
		Desc: "Add two numbers",
		ParamsOneOf: schema.NewParamsOneOfByParams(
			map[string]*schema.ParameterInfo{
				"a": {
					Type:     schema.Integer,
					Required: true,
				},
				"b": {
					Type:     schema.Integer,
					Required: true,
				},
			},
		),
	}
}

func TestNewToolExplicitSchema(t *testing.T) {
	invokable, err := NewTool(
		explicitInfo(),
		addHandler,
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	got, err := invokable.InvokableRun(
		ctx, `{"a":1,"b":2}`,
	)

	if err != nil || got != `{"sum":3}` {
		t.Fatalf("got %q, %v", got, err)
	}

	_, err = invokable.InvokableRun(
		ctx, `{"a":1}`,
	)

	if !errors.Is(err, tool.ErrInvalidArguments) {
		t.Fatalf("got %v", err)
	}
}

func TestNewToolInvalidInfo(t *testing.T) {
	for _, info := range []*schema.ToolInfo{
		nil,
		{},
		{Name: "add", Desc: "Add numbers"},
	} {
		_, err := NewTool(info, addHandler)

		if !errors.Is(err, tool.ErrInvalidConfig) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestInvokeOptions(t *testing.T) {
	invokable, err := InferOptionableTool(
		structured.NewSchemaRegistry(),
		"add",
		"Add numbers",
		func(
			ctx context.Context,
			input addInput,
			opts ...tool.Option,
		) (addOutput, error) {
			options := tool.GetImplSpecificOptions[runOptions](nil, opts...)

			return addOutput{
				Sum: input.A + input.B +
					options.Offset,
			}, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	got, err := invokable.InvokableRun(
		ctx,
		`{"a":1,"b":2}`,
		withOffset(10),
	)

	if err != nil || got != `{"sum":13}` {
		t.Fatalf("got %q, %v", got, err)
	}

	got, err = invokable.InvokableRun(
		ctx, `{"a":1,"b":2}`,
	)

	if err != nil || got != `{"sum":3}` {
		t.Fatalf("options leaked: %q, %v", got, err)
	}
}

func TestInvokeStringOutput(t *testing.T) {
	invokable, err := InferTool(
		structured.NewSchemaRegistry(),
		"text",
		"Return text",
		func(
			ctx context.Context,
			input addInput,
		) (string, error) {
			return "hello", nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := invokable.InvokableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)

	if err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestInferStreamTool(t *testing.T) {
	streamable, err := InferStreamTool(
		structured.NewSchemaRegistry(),
		"add",
		"Add numbers",
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[addOutput], error) {
			return schema.StreamReaderFromArray(
				[]addOutput{
					{Sum: input.A},
					{Sum: input.A + input.B},
				},
			), nil
		},
		WithParallelSafe(true),
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := streamable.(tool.InvokableTool); ok {
		t.Fatal("unexpected invoke capability")
	}

	ctx := context.Background()

	info, err := streamable.Info(ctx)

	if err != nil || !info.ParallelSafe {
		t.Fatal("incorrect metadata")
	}

	sr, err := streamable.StreamableRun(
		ctx, `{"a":2,"b":3}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	for _, want := range []string{
		`{"sum":2}`, `{"sum":5}`,
	} {
		got, err := sr.Recv()

		if err != nil || got != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}

	if _, err := sr.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestStreamOptions(t *testing.T) {
	streamable, err := InferOptionableStreamTool(
		structured.NewSchemaRegistry(),
		"add",
		"Add numbers",
		func(
			ctx context.Context,
			input addInput,
			opts ...tool.Option,
		) (*schema.StreamReader[addOutput], error) {
			options := tool.GetImplSpecificOptions[runOptions](nil, opts...)

			return schema.StreamReaderFromArray(
				[]addOutput{
					{
						Sum: input.A + input.B +
							options.Offset,
					},
				},
			), nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
		withOffset(10),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got != `{"sum":13}` {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestNewStreamTool(t *testing.T) {
	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			return schema.StreamReaderFromArray(
				[]string{"Hello", " World"},
			), nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	for _, want := range []string{
		"Hello", " World",
	} {
		got, err := sr.Recv()

		if err != nil || got != want {
			t.Fatalf("got %q, %v", got, err)
		}
	}
}

func TestStreamInvalidArguments(t *testing.T) {
	called := false

	streamable, err := InferStreamTool(
		structured.NewSchemaRegistry(),
		"add",
		"Add numbers",
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			called = true
			return nil, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	for _, arguments := range []string{
		`invalid`,
		`{"a":1}`,
		`{"a":-1,"b":2}`,
	} {
		sr, err := streamable.StreamableRun(
			context.Background(), arguments,
		)

		if sr != nil ||
			!errors.Is(err, tool.ErrInvalidArguments) {
			t.Fatalf("got %+v, %v", sr, err)
		}
	}

	if called {
		t.Fatal("handler executed with invalid arguments")
	}
}

func TestStreamHandlerError(t *testing.T) {
	expected := errors.New("handler failed")

	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			return nil, expected
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)

	if sr != nil ||
		!errors.Is(err, expected) ||
		!errors.Is(err, tool.ErrToolExecution) {
		t.Fatalf("got %+v, %v", sr, err)
	}
}

func TestStreamNilReader(t *testing.T) {
	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			return nil, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)

	if sr != nil ||
		!errors.Is(err, tool.ErrToolExecution) {
		t.Fatalf("got %+v, %v", sr, err)
	}
}

type observedOutput struct {
	calls *int
}

func (o observedOutput) MarshalJSON() ([]byte, error) {
	*o.calls = *o.calls + 1

	return []byte(`{"value":1}`), nil
}

func TestStreamLazyEncoding(t *testing.T) {
	calls := 0

	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[observedOutput], error) {
			return schema.StreamReaderFromArray(
				[]observedOutput{
					{calls: &calls},
					{calls: &calls},
				},
			), nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	if calls != 0 {
		t.Fatal("unexpected eager encoding")
	}

	got, err := sr.Recv()

	if err != nil ||
		got != `{"value":1}` ||
		calls != 1 {
		t.Fatalf(
			"got %q, %v, calls=%d",
			got, err, calls,
		)
	}
}

func TestStreamEncodingError(t *testing.T) {
	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[chan int], error) {
			return schema.StreamReaderFromArray(
				[]chan int{make(chan int)},
			), nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	_, err = sr.Recv()

	if !errors.Is(err, tool.ErrOutputEncode) {
		t.Fatalf("got %v", err)
	}
}

func TestStreamUpstreamError(t *testing.T) {
	expected := errors.New("upstream failed")

	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			sr, sw := schema.Pipe[string](2)

			sw.Send("first", nil)
			sw.Send("", expected)
			sw.Close()

			return sr, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got != "first" {
		t.Fatalf("got %q, %v", got, err)
	}

	_, err = sr.Recv()

	if !errors.Is(err, expected) {
		t.Fatalf("got %v", err)
	}
}

func TestStreamClosePropagation(t *testing.T) {
	upstream, writer := schema.Pipe[string](0)
	defer writer.Close()

	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			return upstream, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	sr, err := streamable.StreamableRun(
		context.Background(),
		`{"a":1,"b":2}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	sr.Close()

	if !writer.Send("unread", nil) {
		t.Fatal("upstream reader was not closed")
	}
}

func TestStreamCanceled(t *testing.T) {
	called := false

	streamable, err := NewStreamTool(
		explicitInfo(),
		func(
			ctx context.Context,
			input addInput,
		) (*schema.StreamReader[string], error) {
			called = true
			return nil, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	cancel()

	sr, err := streamable.StreamableRun(
		ctx, `{"a":1,"b":2}`,
	)

	if sr != nil ||
		!errors.Is(err, context.Canceled) ||
		called {
		t.Fatalf("got %+v, %v", sr, err)
	}
}
