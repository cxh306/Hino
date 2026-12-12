package compose

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strconv"
	"testing"

	"hino/schema"
)

func TestInvokableLambda(t *testing.T) {
	ctx := context.Background()

	lambda := InvokableLambda(
		func(ctx context.Context, input string) (int, error) {
			return strconv.Atoi(input)
		},
	)

	r := lambda.executor

	if r.inputType != reflect.TypeFor[string]() {
		t.Fatal("unexpected input type")
	}

	if r.outputType != reflect.TypeFor[int]() {
		t.Fatal("unexpected output type")
	}

	// 测试原生 Invoke
	output, err := r.i(ctx, "123")
	if err != nil {
		t.Fatal(err)
	}

	if output != 123 {
		t.Fatalf("unexpected output: %v", output)
	}

	// 测试自动转换后的 Transform
	input := schema.StreamReaderFromArray(
		[]string{"1", "23"},
	)

	outputStream, err := r.t(
		ctx,
		packStreamReader(input),
	)
	if err != nil {
		t.Fatal(err)
	}

	reader, ok := unpackStreamReader[int](outputStream)
	if !ok {
		t.Fatal("unexpected stream type")
	}
	defer reader.Close()

	value, err := reader.Recv()
	if err != nil {
		t.Fatal(err)
	}

	if value != 123 {
		t.Fatalf("unexpected value: %d", value)
	}

	if _, err = reader.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestStreamableLambda(t *testing.T) {
	ctx := context.Background()

	lambda := StreamableLambda(
		func(
			ctx context.Context,
			input string,
		) (*schema.StreamReader[string], error) {
			return schema.StreamReaderFromArray(
				[]string{"Hello", " ", input},
			), nil
		},
	)

	// 测试 Stream -> Invoke 自动转换
	output, err := lambda.executor.i(ctx, "Hino")
	if err != nil {
		t.Fatal(err)
	}

	if output != "Hello Hino" {
		t.Fatalf("unexpected output: %v", output)
	}
}

func TestLambdaErrorPropagation(t *testing.T) {
	expected := errors.New("execution failed")

	lambda := InvokableLambda(
		func(ctx context.Context, input string) (string, error) {
			return "", expected
		},
	)

	_, err := lambda.executor.i(
		context.Background(),
		"input",
	)

	if !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLambdaNilFunction(t *testing.T) {
	cases := map[string]func(){
		"invoke": func() {
			InvokableLambda[string, string](nil)
		},
		"stream": func() {
			StreamableLambda[string, string](nil)
		},
	}

	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()

			run()
		})
	}
}
