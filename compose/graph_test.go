package compose

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strconv"
	"testing"

	"hino/schema"
)

func graphMust(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func graphIdentityLambda() *Lambda {
	return InvokableLambda(
		func(ctx context.Context, input string) (string, error) {
			return input, nil
		},
	)
}

// 验证真正的异构组件编排。
func TestGraphInvoke(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[string, string]()

	m := &nodeTestModel{}

	// 故意打乱节点注册顺序。
	graphMust(t, g.AddChatModelNode("model", m))

	graphMust(t, g.AddLambdaNode(
		"output",
		InvokableLambda(
			func(ctx context.Context, msg *schema.Message) (string, error) {
				return msg.Content, nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"prompt",
		InvokableLambda(
			func(ctx context.Context, input string) ([]*schema.Message, error) {
				return []*schema.Message{
					schema.UserMessage(input),
				}, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "prompt"))
	graphMust(t, g.AddEdge("prompt", "model"))
	graphMust(t, g.AddEdge("model", "output"))
	graphMust(t, g.AddEdge("output", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	// Compile 不应该真正执行模型。
	if m.generateCalls != 0 {
		t.Fatal("model executed during compilation")
	}

	result, err := r.Invoke(ctx, "hello")
	graphMust(t, err)

	if result != "Hello Hino" {
		t.Fatalf("unexpected result: %s", result)
	}

	if m.generateCalls != 1 {
		t.Fatal("expected one model call")
	}

	// 编译后的 Runnable 应该可以重复执行。
	_, err = r.Invoke(ctx, "hello again")
	graphMust(t, err)

	if m.generateCalls != 2 {
		t.Fatal("expected two model calls")
	}
}

// 验证 Graph 输入输出可以是不同类型。
func TestGraphDifferentInputOutput(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[string, int]()

	graphMust(t, g.AddLambdaNode(
		"parse",
		InvokableLambda(
			func(ctx context.Context, input string) (int, error) {
				return strconv.Atoi(input)
			},
		),
	))

	graphMust(t, g.AddEdge(START, "parse"))
	graphMust(t, g.AddEdge("parse", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	result, err := r.Invoke(ctx, "123")
	graphMust(t, err)

	if result != 123 {
		t.Fatalf("unexpected result: %d", result)
	}
}

// 验证接口赋值关系。
func TestGraphAssignableType(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode(
		"buffer",
		InvokableLambda(
			func(ctx context.Context, input string) (*bytes.Buffer, error) {
				return bytes.NewBufferString(input), nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"reader",
		InvokableLambda(
			func(ctx context.Context, input io.Reader) (string, error) {
				data, err := io.ReadAll(input)
				return string(data), err
			},
		),
	))

	graphMust(t, g.AddEdge(START, "buffer"))
	graphMust(t, g.AddEdge("buffer", "reader"))
	graphMust(t, g.AddEdge("reader", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	output, err := r.Invoke(ctx, "hello")
	graphMust(t, err)

	if output != "hello" {
		t.Fatalf("unexpected output: %s", output)
	}
}

func TestGraphValidateEdge(t *testing.T) {
	cases := []struct {
		name string
		from reflect.Type
		to   reflect.Type
		ok   bool
	}{
		{
			"same type",
			reflect.TypeFor[string](),
			reflect.TypeFor[string](),
			true,
		},
		{
			"numeric conversion",
			reflect.TypeFor[int](),
			reflect.TypeFor[float64](),
			false,
		},
		{
			"interface assignment",
			reflect.TypeFor[*bytes.Buffer](),
			reflect.TypeFor[io.Reader](),
			true,
		},
		{
			"concrete to any",
			reflect.TypeFor[string](),
			reflect.TypeFor[any](),
			true,
		},
		{
			"any to concrete",
			reflect.TypeFor[any](),
			reflect.TypeFor[string](),
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEdge("A", "B", tc.from, tc.to)

			if (err == nil) != tc.ok {
				t.Fatalf("unexpected validation result: %v", err)
			}
		})
	}
}

// 验证节点和边注册错误。
func TestGraphBuildErrors(t *testing.T) {
	g := NewGraph[string, string]()
	lambda := graphIdentityLambda()

	graphMust(t, g.AddLambdaNode("A", lambda))
	graphMust(t, g.AddLambdaNode("B", lambda))
	graphMust(t, g.AddEdge(START, "A"))

	cases := map[string]func() error{
		"duplicate node": func() error {
			return g.AddLambdaNode("A", lambda)
		},
		"reserved key": func() error {
			return g.AddLambdaNode(START, lambda)
		},
		"empty key": func() error {
			return g.AddLambdaNode("", lambda)
		},
		"nil lambda": func() error {
			return g.AddLambdaNode("C", nil)
		},
		"unknown source": func() error {
			return g.AddEdge("unknown", "A")
		},
		"unknown target": func() error {
			return g.AddEdge("A", "unknown")
		},
		"edge from END": func() error {
			return g.AddEdge(END, "A")
		},
		"edge to START": func() error {
			return g.AddEdge("A", START)
		},
		"duplicate edge": func() error {
			return g.AddEdge(START, "A")
		},
		"multiple successors": func() error {
			return g.AddEdge(START, "B")
		},
	}

	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			if err := fn(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

// 验证三种非法拓扑。
func TestGraphInvalidTopology(t *testing.T) {
	cases := []struct {
		name  string
		edges [][2]string
	}{
		{
			name: "missing END",
			edges: [][2]string{
				{START, "A"},
				{"A", "B"},
			},
		},
		{
			name: "cycle",
			edges: [][2]string{
				{START, "A"},
				{"A", "B"},
				{"B", "A"},
			},
		},
		{
			name: "unreachable node",
			edges: [][2]string{
				{START, "A"},
				{"A", END},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGraph[string, string]()
			lambda := graphIdentityLambda()

			graphMust(t, g.AddLambdaNode("A", lambda))
			graphMust(t, g.AddLambdaNode("B", lambda))

			for _, edge := range tc.edges {
				graphMust(t, g.AddEdge(edge[0], edge[1]))
			}

			if _, err := g.Compile(context.Background()); err == nil {
				t.Fatal("expected compile error")
			}
		})
	}
}

// 验证类型错误发生在 Compile，而不是 Run。
func TestGraphCompileTypeMismatch(t *testing.T) {
	g := NewGraph[string, string]()
	calls := 0

	graphMust(t, g.AddLambdaNode(
		"A",
		InvokableLambda(
			func(ctx context.Context, input string) (int, error) {
				calls++
				return len(input), nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"B",
		InvokableLambda(
			func(ctx context.Context, input float64) (string, error) {
				calls++
				return "result", nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", "B"))
	graphMust(t, g.AddEdge("B", END))

	_, err := g.Compile(context.Background())

	if err == nil {
		t.Fatal("expected type mismatch")
	}

	if calls != 0 {
		t.Fatal("nodes must not execute during compilation")
	}
}

// 验证 START 和 END 的边界类型。
func TestGraphBoundaryTypeMismatch(t *testing.T) {
	t.Run("input", func(t *testing.T) {
		g := NewGraph[int, string]()

		graphMust(t, g.AddLambdaNode(
			"A", graphIdentityLambda(),
		))
		graphMust(t, g.AddEdge(START, "A"))
		graphMust(t, g.AddEdge("A", END))

		if _, err := g.Compile(context.Background()); err == nil {
			t.Fatal("expected input type mismatch")
		}
	})

	t.Run("output", func(t *testing.T) {
		g := NewGraph[string, int]()

		graphMust(t, g.AddLambdaNode(
			"A", graphIdentityLambda(),
		))
		graphMust(t, g.AddEdge(START, "A"))
		graphMust(t, g.AddEdge("A", END))

		if _, err := g.Compile(context.Background()); err == nil {
			t.Fatal("expected output type mismatch")
		}
	})
}

// 验证错误传播与失败后停止执行。
func TestGraphErrorPropagation(t *testing.T) {
	g := NewGraph[string, string]()
	expected := errors.New("node failed")
	executed := false

	graphMust(t, g.AddLambdaNode(
		"A",
		InvokableLambda(
			func(ctx context.Context, input string) (string, error) {
				return "", expected
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"B",
		InvokableLambda(
			func(ctx context.Context, input string) (string, error) {
				executed = true
				return input, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", "B"))
	graphMust(t, g.AddEdge("B", END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	_, err = r.Invoke(context.Background(), "hello")

	if !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}

	if executed {
		t.Fatal("downstream node must not execute")
	}
}

// 验证 Context 取消后不执行下游节点。
func TestGraphContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	g := NewGraph[string, string]()
	executed := false

	graphMust(t, g.AddLambdaNode(
		"A",
		InvokableLambda(
			func(ctx context.Context, input string) (string, error) {
				cancel()
				return input, nil
			},
		),
	))

	graphMust(t, g.AddLambdaNode(
		"B",
		InvokableLambda(
			func(ctx context.Context, input string) (string, error) {
				executed = true
				return input, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", "B"))
	graphMust(t, g.AddEdge("B", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	_, err = r.Invoke(ctx, "hello")

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if executed {
		t.Fatal("downstream node must not execute")
	}
}

// 验证已有 Runnable 模式转换能力。
func TestGraphRunnableModes(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode(
		"A",
		InvokableLambda(
			func(ctx context.Context, input string) (string, error) {
				return input + "!", nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	output, err := r.Invoke(ctx, "hello")
	graphMust(t, err)

	if output != "hello!" {
		t.Fatal(output)
	}

	stream, err := r.Stream(ctx, "hello")
	graphMust(t, err)
	defer stream.Close()

	chunk, err := stream.Recv()
	graphMust(t, err)

	if chunk != "hello!" {
		t.Fatal(chunk)
	}

	if _, err := stream.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}

	output, err = r.Collect(
		ctx,
		schema.StreamReaderFromArray(
			[]string{"hel", "lo"},
		),
	)
	graphMust(t, err)

	if output != "hello!" {
		t.Fatal(output)
	}

	transformed, err := r.Transform(
		ctx,
		schema.StreamReaderFromArray(
			[]string{"hel", "lo"},
		),
	)
	graphMust(t, err)
	defer transformed.Close()

	chunk, err = transformed.Recv()
	graphMust(t, err)

	if chunk != "hello!" {
		t.Fatal(chunk)
	}
}

// 验证合法的 nil 接口输出。
func TestGraphNilInterfaceOutput(t *testing.T) {
	g := NewGraph[string, io.Reader]()

	graphMust(t, g.AddLambdaNode(
		"A",
		InvokableLambda(
			func(ctx context.Context, input string) (io.Reader, error) {
				return nil, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	result, err := r.Invoke(context.Background(), "hello")
	graphMust(t, err)

	if result != nil {
		t.Fatal("expected nil output")
	}
}

// 验证编译产物独立于后续拓扑修改。
func TestGraphCompiledSnapshot(t *testing.T) {
	ctx := context.Background()
	g := NewGraph[string, string]()

	graphMust(t, g.AddLambdaNode("A", graphIdentityLambda()))
	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	graphMust(t, g.AddLambdaNode("B", graphIdentityLambda()))

	if _, err := g.Compile(ctx); err == nil {
		t.Fatal("expected unreachable node error")
	}

	output, err := r.Invoke(ctx, "hello")
	graphMust(t, err)

	if output != "hello" {
		t.Fatal(output)
	}
}

func TestGraphDirectEdge(t *testing.T) {
	g := NewGraph[string, string]()
	graphMust(t, g.AddEdge(START, END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	result, err := r.Invoke(context.Background(), "hello")
	graphMust(t, err)

	if result != "hello" {
		t.Fatal(result)
	}
}

func TestGraphUnsupportedOption(t *testing.T) {
	g := NewGraph[string, string]()
	graphMust(t, g.AddEdge(START, END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	if _, err := r.Invoke(
		context.Background(),
		"hello",
		Option{},
	); err == nil {
		t.Fatal("expected unsupported option error")
	}
}
