package compose

import (
	"context"
	"errors"
	"fmt"
	"hino/components/model"
	"hino/schema"
	"testing"
)

type stateTestData struct {
	Count int
}

func TestGraphStateProcess(t *testing.T) {
	g := NewGraph[int, int](
		WithGenLocalState(
			func(ctx context.Context) *stateTestData {
				return &stateTestData{}
			},
		),
	)

	counter := InvokableLambda(
		func(ctx context.Context, input int) (int, error) {
			var result int

			err := ProcessState[*stateTestData](
				ctx,
				func(ctx context.Context, s *stateTestData) error {
					s.Count += input
					result = s.Count
					return nil
				},
			)

			return result, err
		},
	)

	graphMust(t, g.AddLambdaNode("A", counter))
	graphMust(t, g.AddLambdaNode("B", counter))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", "B"))
	graphMust(t, g.AddEdge("B", END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	for i := 1; i <= 10; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()

			result, err := r.Invoke(
				context.Background(),
				i,
			)
			graphMust(t, err)

			if result != i*2 {
				t.Fatalf(
					"expected %d, got %d",
					i*2, result,
				)
			}
		})
	}
}

func TestGraphStateHandlers(t *testing.T) {
	ctx := context.Background()

	g := NewGraph[int, int](
		WithGenLocalState(
			func(ctx context.Context) *stateTestData {
				return &stateTestData{}
			},
		),
	)

	lambda := InvokableLambda(
		func(ctx context.Context, input int) (int, error) {
			return input * 2, nil
		},
	)

	graphMust(t, g.AddLambdaNode(
		"A",
		lambda,
		WithStatePreHandler(
			func(
				ctx context.Context,
				input int,
				s *stateTestData,
			) (int, error) {
				s.Count = input
				return input + 1, nil
			},
		),
		WithStatePostHandler(
			func(
				ctx context.Context,
				output int,
				s *stateTestData,
			) (int, error) {
				return output + s.Count, nil
			},
		),
	))

	// 复用同一个 Lambda，但不注册 Handler。
	graphMust(t, g.AddLambdaNode("B", lambda))

	graphMust(t, g.AddEdge(START, "A"))
	graphMust(t, g.AddEdge("A", "B"))
	graphMust(t, g.AddEdge("B", END))

	r, err := g.Compile(ctx)
	graphMust(t, err)

	result, err := r.Invoke(ctx, 3)
	graphMust(t, err)

	if result != 22 {
		t.Fatalf("expected 22, got %d", result)
	}
}

func TestGraphStateCompileErrors(t *testing.T) {
	type OtherState struct {
		Value string
	}

	generator := WithGenLocalState(
		func(ctx context.Context) *stateTestData {
			return &stateTestData{}
		},
	)

	cases := []struct {
		name    string
		opts    []GraphOption
		nodeOpt GraphAddNodeOpt
	}{
		{
			name: "missing state generator",
			nodeOpt: WithStatePreHandler(
				func(
					ctx context.Context,
					input string,
					s *stateTestData,
				) (string, error) {
					return input, nil
				},
			),
		},
		{
			name: "wrong state type",
			opts: []GraphOption{generator},
			nodeOpt: WithStatePreHandler(
				func(
					ctx context.Context,
					input string,
					s *OtherState,
				) (string, error) {
					return input, nil
				},
			),
		},
		{
			name: "wrong pre handler input",
			opts: []GraphOption{generator},
			nodeOpt: WithStatePreHandler(
				func(
					ctx context.Context,
					input int,
					s *stateTestData,
				) (int, error) {
					return input, nil
				},
			),
		},
		{
			name: "wrong post handler output",
			opts: []GraphOption{generator},
			nodeOpt: WithStatePostHandler(
				func(
					ctx context.Context,
					output int,
					s *stateTestData,
				) (int, error) {
					return output, nil
				},
			),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGraph[string, string](tc.opts...)

			graphMust(t, g.AddLambdaNode(
				"A",
				graphIdentityLambda(),
				tc.nodeOpt,
			))

			graphMust(t, g.AddEdge(START, "A"))
			graphMust(t, g.AddEdge("A", END))

			if _, err := g.Compile(
				context.Background(),
			); err == nil {
				t.Fatal("expected compile error")
			}
		})
	}
}

func TestGraphStateHandlerErrors(t *testing.T) {
	expected := errors.New("handler failed")

	for _, failAt := range []string{
		"pre", "node", "post",
	} {
		t.Run(failAt, func(t *testing.T) {
			var executed []string

			g := NewGraph[string, string](
				WithGenLocalState(
					func(ctx context.Context) *stateTestData {
						return &stateTestData{}
					},
				),
			)

			graphMust(t, g.AddLambdaNode(
				"A",
				InvokableLambda(
					func(ctx context.Context, input string) (string, error) {
						executed = append(executed, "node")

						if failAt == "node" {
							return "", expected
						}

						return input, nil
					},
				),
				WithStatePreHandler(
					func(
						ctx context.Context,
						input string,
						s *stateTestData,
					) (string, error) {
						executed = append(executed, "pre")

						if failAt == "pre" {
							return "", expected
						}

						return input, nil
					},
				),
				WithStatePostHandler(
					func(
						ctx context.Context,
						output string,
						s *stateTestData,
					) (string, error) {
						executed = append(executed, "post")

						if failAt == "post" {
							return "", expected
						}

						return output, nil
					},
				),
			))

			graphMust(t, g.AddEdge(START, "A"))
			graphMust(t, g.AddEdge("A", END))

			r, err := g.Compile(context.Background())
			graphMust(t, err)

			_, err = r.Invoke(
				context.Background(),
				"hello",
			)

			if !errors.Is(err, expected) {
				t.Fatalf("unexpected error: %v", err)
			}

			want := map[string]int{
				"pre":  1,
				"node": 2,
				"post": 3,
			}[failAt]

			if len(executed) != want {
				t.Fatalf(
					"unexpected execution: %v",
					executed,
				)
			}

			order := []string{"pre", "node", "post"}

			for i, stage := range executed {
				if stage != order[i] {
					t.Fatal("unexpected execution order")
				}
			}
		})
	}
}

func TestGraphStateLifecycle(t *testing.T) {
	created := 0

	g := NewGraph[string, string](
		WithGenLocalState(
			func(ctx context.Context) *stateTestData {
				created++
				return &stateTestData{}
			},
		),
	)

	graphMust(t, g.AddEdge(START, END))

	r, err := g.Compile(context.Background())
	graphMust(t, err)

	if created != 0 {
		t.Fatal("state created during compilation")
	}

	for i := 0; i < 3; i++ {
		_, err := r.Invoke(
			context.Background(),
			"hello",
		)
		graphMust(t, err)
	}

	if created != 3 {
		t.Fatalf("expected 3 states, got %d", created)
	}
}

func TestProcessStateMissing(t *testing.T) {
	err := ProcessState[*stateTestData](
		context.Background(),
		func(ctx context.Context, s *stateTestData) error {
			t.Fatal("handler must not execute")
			return nil
		},
	)

	if err == nil {
		t.Fatal("expected missing state error")
	}
}

type stateTestModel struct {
	nodeTestModel
}

func (m *stateTestModel) Generate(
	ctx context.Context,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.Message, error) {
	switch len(input) {
	case 1:
		if input[0].Role != schema.User {
			return nil, errors.New("expected user message")
		}

		return schema.AssistantMessage(
			"",
			[]schema.ToolCall{
				newTestToolCall(
					"call_1",
					"echo",
					`{"value":"hello"}`,
				),
			},
		), nil

	case 3:
		if input[0].Role != schema.User ||
			input[1].Role != schema.Assistant ||
			input[2].Role != schema.Tool {
			return nil, errors.New("invalid message history")
		}

		if len(input[1].ToolCalls) != 1 ||
			input[2].ToolCallID != input[1].ToolCalls[0].ID {
			return nil, errors.New("invalid tool call history")
		}

		return schema.AssistantMessage(
			input[0].Content+": done",
			nil,
		), nil

	default:
		return nil, fmt.Errorf(
			"unexpected message count: %d",
			len(input),
		)
	}
}

type stateTestHistory struct {
	Messages []*schema.Message
}

func TestGraphStateReAct(t *testing.T) {
	ctx := context.Background()

	g := NewGraph[
		[]*schema.Message,
		*schema.Message,
	](
		WithGenLocalState(
			func(ctx context.Context) *stateTestHistory {
				return &stateTestHistory{}
			},
		),
	)

	graphMust(t, g.AddChatModelNode(
		"model",
		&stateTestModel{},
		WithStatePreHandler(
			func(
				ctx context.Context,
				input []*schema.Message,
				s *stateTestHistory,
			) ([]*schema.Message, error) {
				s.Messages = append(
					s.Messages,
					input...,
				)

				return s.Messages, nil
			},
		),
	))

	toolsNode := mustToolsNode(
		t,
		newEchoTestTool(),
	)

	graphMust(t, g.AddToolsNode(
		"tools",
		toolsNode,
		WithStatePreHandler(
			func(
				ctx context.Context,
				input *schema.Message,
				s *stateTestHistory,
			) (*schema.Message, error) {
				s.Messages = append(
					s.Messages,
					input,
				)

				return input, nil
			},
		),
	))

	graphMust(t, g.AddEdge(START, "model"))

	graphMust(t, g.AddBranch(
		"model",
		NewGraphBranch(
			func(
				ctx context.Context,
				msg *schema.Message,
			) (string, error) {
				if len(msg.ToolCalls) > 0 {
					return "tools", nil
				}

				return END, nil
			},
			map[string]bool{
				"tools": true,
				END:     true,
			},
		),
	))

	graphMust(t, g.AddEdge("tools", "model"))

	r, err := g.Compile(
		ctx,
		WithMaxRunSteps(3),
	)
	graphMust(t, err)

	// 同一个 Graph 处理两个独立用户请求。
	for _, prompt := range []string{
		"hello", "Hino",
	} {
		output, err := r.Invoke(
			ctx,
			[]*schema.Message{
				schema.UserMessage(prompt),
			},
		)
		graphMust(t, err)

		if output.Content != prompt+": done" {
			t.Fatalf(
				"unexpected output: %s",
				output.Content,
			)
		}
	}
}
