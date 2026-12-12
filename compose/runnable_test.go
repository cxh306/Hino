package compose

import (
	"context"
	"hino/schema"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/pkg/errors"
)

func readTestStream[T any](
	sr *schema.StreamReader[T],
) ([]T, error) {
	defer sr.Close()

	var result []T

	for {
		chunk, err := sr.Recv()

		if err == io.EOF {
			return result, nil
		}

		if err != nil {
			return nil, err
		}

		result = append(result, chunk)
	}
}

func newTestRunnable() Runnable[string, string] {
	return &runnablePacker[string, string, Option]{
		i: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (string, error) {
			return strings.ToUpper(input), nil
		},

		s: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			chunks := make([]string, 0, len(input))

			for _, r := range input {
				chunks = append(
					chunks,
					strings.ToUpper(string(r)),
				)
			}

			return schema.StreamReaderFromArray(
				chunks,
			), nil
		},

		c: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (string, error) {
			chunks, err := readTestStream(input)

			if err != nil {
				return "", err
			}

			return strings.ToUpper(
				strings.Join(chunks, ""),
			), nil
		},

		t: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			return schema.StreamReaderWithConvert(
				input,
				func(chunk string) (string, error) {
					return strings.ToUpper(chunk), nil
				},
			), nil
		},
	}
}

func TestRunnableInvoke(t *testing.T) {
	r := newTestRunnable()

	got, err := r.Invoke(
		context.Background(),
		"hello",
	)

	if err != nil || got != "HELLO" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRunnableStream(t *testing.T) {
	r := newTestRunnable()

	sr, err := r.Stream(
		context.Background(),
		"hello",
	)

	if err != nil {
		t.Fatal(err)
	}

	got, err := readTestStream(sr)

	want := []string{"H", "E", "L", "L", "O"}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestRunnableCollect(t *testing.T) {
	r := newTestRunnable()

	input := schema.StreamReaderFromArray(
		[]string{"he", "llo"},
	)

	got, err := r.Collect(
		context.Background(),
		input,
	)

	if err != nil || got != "HELLO" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRunnableTransform(t *testing.T) {
	r := newTestRunnable()

	input := schema.StreamReaderFromArray(
		[]string{"he", "llo"},
	)

	sr, err := r.Transform(
		context.Background(),
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	got, err := readTestStream(sr)

	want := []string{"HE", "LLO"}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestRunnableNativeDispatch(t *testing.T) {
	var calls []string

	r := &runnablePacker[string, string, Option]{
		i: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (string, error) {
			calls = append(calls, "invoke")
			return input, nil
		},

		s: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			calls = append(calls, "stream")

			return schema.StreamReaderFromArray(
				[]string{input},
			), nil
		},

		c: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (string, error) {
			calls = append(calls, "collect")
			defer input.Close()

			return input.Recv()
		},

		t: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			calls = append(calls, "transform")
			return input, nil
		},
	}

	ctx := context.Background()

	if _, err := r.Invoke(ctx, "a"); err != nil {
		t.Fatal(err)
	}

	sr, err := r.Stream(ctx, "b")

	if err != nil {
		t.Fatal(err)
	}

	sr.Close()

	if _, err := r.Collect(
		ctx,
		schema.StreamReaderFromArray([]string{"c"}),
	); err != nil {
		t.Fatal(err)
	}

	sr, err = r.Transform(
		ctx,
		schema.StreamReaderFromArray([]string{"d"}),
	)

	if err != nil {
		t.Fatal(err)
	}

	sr.Close()

	want := []string{
		"invoke", "stream", "collect", "transform",
	}

	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

type testRunnableOption struct {
	Prefix string
}

func TestRunnableTypedOption(t *testing.T) {
	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	r := &runnablePacker[
		string,
		string,
		testRunnableOption,
	]{
		i: func(
			received context.Context,
			input string,
			opts ...testRunnableOption,
		) (string, error) {
			if received != ctx {
				t.Fatal("context was replaced")
			}

			if len(opts) != 2 {
				t.Fatal("options were not forwarded")
			}

			return opts[0].Prefix +
				opts[1].Prefix +
				input, nil
		},
	}

	got, err := r.Invoke(
		ctx,
		"hello",
		testRunnableOption{Prefix: "A:"},
		testRunnableOption{Prefix: "B:"},
	)

	if err != nil || got != "A:B:hello" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRunnableErrors(t *testing.T) {
	expected := errors.New("execution failed")

	r := &runnablePacker[string, string, Option]{
		i: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (string, error) {
			return "", expected
		},

		s: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			return nil, expected
		},

		c: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (string, error) {
			defer input.Close()
			return "", expected
		},

		t: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			input.Close()
			return nil, expected
		},
	}

	ctx := context.Background()

	if _, err := r.Invoke(ctx, "a"); err != expected {
		t.Fatalf("invoke: %v", err)
	}

	if _, err := r.Stream(ctx, "a"); err != expected {
		t.Fatalf("stream: %v", err)
	}

	if _, err := r.Collect(
		ctx,
		schema.StreamReaderFromArray([]string{"a"}),
	); err != expected {
		t.Fatalf("collect: %v", err)
	}

	if _, err := r.Transform(
		ctx,
		schema.StreamReaderFromArray([]string{"a"}),
	); err != expected {
		t.Fatalf("transform: %v", err)
	}
}

func TestRunnableTransformLazy(t *testing.T) {
	calls := 0

	r := &runnablePacker[string, string, Option]{
		t: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...Option,
		) (*schema.StreamReader[string], error) {
			return schema.StreamReaderWithConvert(
				input,
				func(chunk string) (string, error) {
					calls++

					return strings.ToUpper(chunk), nil
				},
			), nil
		},
	}

	input := schema.StreamReaderFromArray(
		[]string{"a", "b", "c"},
	)

	sr, err := r.Transform(
		context.Background(),
		input,
	)

	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	if calls != 0 {
		t.Fatal("transform consumed input eagerly")
	}

	got, err := sr.Recv()

	if err != nil || got != "A" || calls != 1 {
		t.Fatalf(
			"got %q, err=%v, calls=%d",
			got, err, calls,
		)
	}
}
