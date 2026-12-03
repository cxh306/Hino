package adapter

import (
	"context"
	"errors"
	"testing"

	"hino/components/tool"
	"hino/schema"
)

type mockTool struct {
	execute func(
		ctx context.Context,
		arguments string,
	) (string, error)
}

var _ tool.Tool = (*mockTool)(nil)

func (m *mockTool) Info() schema.ToolInfo {
	return schema.ToolInfo{
		Name:        "mock_tool",
		Description: "A mock tool for adapter tests",
	}
}

func (m *mockTool) Execute(
	ctx context.Context,
	arguments string,
) (string, error) {
	return m.execute(ctx, arguments)
}

func TestAdaptTool(t *testing.T) {
	expected := `{"occupied":true}`

	mock := &mockTool{
		execute: func(
			ctx context.Context,
			arguments string,
		) (string, error) {
			return expected, nil
		},
	}

	component := AdaptTool(mock)

	result, err := component.Invoke(
		context.Background(),
		`{"port":8080}`,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result != expected {
		t.Fatalf("want %s, got %s", expected, result)
	}
}

func TestAdaptToolError(t *testing.T) {
	expectedErr := errors.New("tool execution failed")

	mock := &mockTool{
		execute: func(
			ctx context.Context,
			arguments string,
		) (string, error) {
			return "", expectedErr
		},
	}

	component := AdaptTool(mock)

	_, err := component.Invoke(
		context.Background(),
		`{"port":8080}`,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("want %v, got %v", expectedErr, err)
	}
}

func TestAdaptToolArguments(t *testing.T) {
	expected := `{"port":8080}`

	called := false

	mock := &mockTool{
		execute: func(
			ctx context.Context,
			arguments string,
		) (string, error) {
			called = true

			if arguments != expected {
				t.Errorf(
					"want %s, got %s",
					expected,
					arguments,
				)
			}

			return "OK", nil
		},
	}

	component := AdaptTool(mock)

	_, err := component.Invoke(
		context.Background(),
		expected,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !called {
		t.Fatal("tool was not called")
	}
}

func TestAdaptToolContext(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	called := false

	mock := &mockTool{
		execute: func(
			received context.Context,
			arguments string,
		) (string, error) {
			called = true

			if received != ctx {
				t.Error("context was not preserved")
			}

			return "", received.Err()
		},
	}

	component := AdaptTool(mock)

	cancel()

	_, err := component.Invoke(
		ctx,
		`{"port":8080}`,
	)

	if !called {
		t.Fatal("tool was not called")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}
