package compose

import (
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"testing"

	"hino/schema"
)

type conversionOption struct {
	Prefix string
}

const (
	modeInvoke = 1 << iota
	modeStream
	modeCollect
	modeTransform
)

func TestRunnableConversionMatrix(t *testing.T) {
	priorities := [][]int{
		{
			modeInvoke, modeStream,
			modeCollect, modeTransform,
		},
		{
			modeStream, modeTransform,
			modeInvoke, modeCollect,
		},
		{
			modeCollect, modeTransform,
			modeInvoke, modeStream,
		},
		{
			modeTransform, modeStream,
			modeCollect, modeInvoke,
		},
	}

	targets := []int{
		modeInvoke,
		modeStream,
		modeCollect,
		modeTransform,
	}

	for mask := 1; mask < 16; mask++ {
		for index, target := range targets {
			t.Run(
				fmt.Sprintf(
					"native=%04b/target=%04b",
					mask, target,
				),
				func(t *testing.T) {
					var expectedNative int

					for _, mode := range priorities[index] {
						if mask&mode != 0 {
							expectedNative = mode
							break
						}
					}

					testRunnableConversion(
						t, mask, target, expectedNative,
					)
				},
			)
		}
	}
}

func testRunnableConversion(
	t *testing.T,
	mask, target, expectedNative int,
) {
	t.Helper()

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	options := []conversionOption{
		{Prefix: "A"},
		{Prefix: "B"},
	}

	var calls []int

	record := func(
		mode int,
		received context.Context,
		input string,
		opts []conversionOption,
	) {
		t.Helper()

		calls = append(calls, mode)

		if received != ctx {
			t.Fatal("context was replaced")
		}

		if input != "hello" {
			t.Fatalf("unexpected input: %q", input)
		}

		if !reflect.DeepEqual(opts, options) {
			t.Fatalf("unexpected options: %v", opts)
		}
	}

	var i Invoke[string, string, conversionOption]
	var s Stream[string, string, conversionOption]
	var c Collect[string, string, conversionOption]
	var tr Transform[string, string, conversionOption]

	if mask&modeInvoke != 0 {
		i = func(
			ctx context.Context,
			input string,
			opts ...conversionOption,
		) (string, error) {
			record(modeInvoke, ctx, input, opts)
			return "XY", nil
		}
	}

	if mask&modeStream != 0 {
		s = func(
			ctx context.Context,
			input string,
			opts ...conversionOption,
		) (*schema.StreamReader[string], error) {
			record(modeStream, ctx, input, opts)

			return schema.StreamReaderFromArray(
				[]string{"X", "Y"},
			), nil
		}
	}

	if mask&modeCollect != 0 {
		c = func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...conversionOption,
		) (string, error) {
			value, err := concatStreamReader(input)
			if err != nil {
				return "", err
			}

			record(modeCollect, ctx, value, opts)
			return "XY", nil
		}
	}

	if mask&modeTransform != 0 {
		tr = func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...conversionOption,
		) (*schema.StreamReader[string], error) {
			value, err := concatStreamReader(input)
			if err != nil {
				return nil, err
			}

			record(modeTransform, ctx, value, opts)

			return schema.StreamReaderFromArray(
				[]string{"X", "Y"},
			), nil
		}
	}

	r := newRunnablePacker(i, s, c, tr, false)

	// Construction must not execute native functions.
	if len(calls) != 0 {
		t.Fatal("native function executed during construction")
	}

	var (
		result string
		output *schema.StreamReader[string]
		err    error
	)

	switch target {
	case modeInvoke:
		result, err = r.Invoke(
			ctx, "hello", options...,
		)

	case modeStream:
		output, err = r.Stream(
			ctx, "hello", options...,
		)

	case modeCollect:
		result, err = r.Collect(
			ctx,
			schema.StreamReaderFromArray(
				[]string{"he", "llo"},
			),
			options...,
		)

	case modeTransform:
		output, err = r.Transform(
			ctx,
			schema.StreamReaderFromArray(
				[]string{"he", "llo"},
			),
			options...,
		)
	}

	if err != nil {
		t.Fatal(err)
	}

	if target == modeStream || target == modeTransform {
		chunks, err := readTestStream(output)
		if err != nil {
			t.Fatal(err)
		}

		want := []string{"XY"}

		if expectedNative == modeStream ||
			expectedNative == modeTransform {
			want = []string{"X", "Y"}
		}

		if !reflect.DeepEqual(chunks, want) {
			t.Fatalf("chunks=%v, want=%v", chunks, want)
		}
	} else if result != "XY" {
		t.Fatalf("unexpected result: %q", result)
	}

	if !reflect.DeepEqual(
		calls, []int{expectedNative},
	) {
		t.Fatalf(
			"calls=%v, expected native=%d",
			calls, expectedNative,
		)
	}
}

func TestRunnableInputConcatError(t *testing.T) {
	expected := errors.New("input failed")
	calls := 0

	r := newRunnablePacker(
		Invoke[string, string, Option](
			func(
				ctx context.Context,
				input string,
				opts ...Option,
			) (string, error) {
				calls++
				return input, nil
			},
		),
		nil, nil, nil, false,
	)

	t.Run("collect", func(t *testing.T) {
		sr, sw := schema.Pipe[string](2)

		sw.Send("partial", nil)
		sw.Send("", expected)
		sw.Close()

		got, err := r.Collect(
			context.Background(), sr,
		)

		if got != "" || !errors.Is(err, expected) {
			t.Fatalf("got %q, %v", got, err)
		}

		assertConcatReaderClosed(t, sw)
	})

	t.Run("transform", func(t *testing.T) {
		sr, sw := schema.Pipe[string](2)

		sw.Send("partial", nil)
		sw.Send("", expected)
		sw.Close()

		got, err := r.Transform(
			context.Background(), sr,
		)

		if got != nil || !errors.Is(err, expected) {
			t.Fatalf("got %v, %v", got, err)
		}

		assertConcatReaderClosed(t, sw)
	})

	if calls != 0 {
		t.Fatal("native function executed after concat error")
	}
}

func TestRunnableOutputConcatError(t *testing.T) {
	expected := errors.New("output failed")

	var writer *schema.StreamWriter[string]

	r := newRunnablePacker(
		nil,
		Stream[string, string, Option](
			func(
				ctx context.Context,
				input string,
				opts ...Option,
			) (*schema.StreamReader[string], error) {
				sr, sw := schema.Pipe[string](2)
				writer = sw

				sw.Send("partial", nil)
				sw.Send("", expected)
				sw.Close()

				return sr, nil
			},
		),
		nil, nil, false,
	)

	ctx := context.Background()

	got, err := r.Invoke(ctx, "hello")

	if got != "" || !errors.Is(err, expected) {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, writer)

	got, err = r.Collect(
		ctx,
		schema.StreamReaderFromArray(
			[]string{"he", "llo"},
		),
	)

	if got != "" || !errors.Is(err, expected) {
		t.Fatalf("got %q, %v", got, err)
	}

	assertConcatReaderClosed(t, writer)
}

func TestRunnableConversionNativeError(t *testing.T) {
	expected := errors.New("native execution failed")

	r := newRunnablePacker(
		Invoke[string, string, Option](
			func(
				ctx context.Context,
				input string,
				opts ...Option,
			) (string, error) {
				return "", expected
			},
		),
		nil, nil, nil, false,
	)

	ctx := context.Background()

	if _, err := r.Invoke(ctx, "hello"); err != expected {
		t.Fatalf("invoke: %v", err)
	}

	if sr, err := r.Stream(ctx, "hello"); sr != nil || err != expected {
		t.Fatalf("stream: %v, %v", sr, err)
	}

	if _, err := r.Collect(
		ctx,
		schema.StreamReaderFromArray([]string{"hello"}),
	); err != expected {
		t.Fatalf("collect: %v", err)
	}

	if sr, err := r.Transform(
		ctx,
		schema.StreamReaderFromArray([]string{"hello"}),
	); sr != nil || err != expected {
		t.Fatalf("transform: %v, %v", sr, err)
	}
}

func TestRunnableConversionLazy(t *testing.T) {
	calls := 0

	r := newRunnablePacker(
		nil, nil, nil,
		Transform[string, string, Option](
			func(
				ctx context.Context,
				input *schema.StreamReader[string],
				opts ...Option,
			) (*schema.StreamReader[string], error) {
				return schema.StreamReaderWithConvert(
					input,
					func(chunk string) (string, error) {
						calls++
						return "[" + chunk + "]", nil
					},
				), nil
			},
		),
		false,
	)

	sr, err := r.Stream(
		context.Background(), "hello",
	)

	if err != nil {
		t.Fatal(err)
	}

	defer sr.Close()

	if calls != 0 {
		t.Fatal("unexpected eager consumption")
	}

	got, err := sr.Recv()

	if err != nil || got != "[hello]" || calls != 1 {
		t.Fatalf(
			"got %q, err=%v, calls=%d",
			got, err, calls,
		)
	}

	if _, err := sr.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}

func TestRunnableTransformByInvokeBarrier(t *testing.T) {
	consumed := 0

	input := schema.StreamReaderWithConvert(
		schema.StreamReaderFromArray(
			[]string{"a", "b", "c"},
		),
		func(chunk string) (string, error) {
			consumed++
			return chunk, nil
		},
	)

	r := newRunnablePacker(
		Invoke[string, string, Option](
			func(
				ctx context.Context,
				input string,
				opts ...Option,
			) (string, error) {
				if consumed != 3 {
					t.Fatal("input was not fully consumed")
				}

				return input, nil
			},
		),
		nil, nil, nil, false,
	)

	output, err := r.Transform(
		context.Background(), input,
	)

	if err != nil {
		t.Fatal(err)
	}

	got, err := readTestStream(output)

	if err != nil ||
		!reflect.DeepEqual(got, []string{"abc"}) {
		t.Fatalf("got %v, %v", got, err)
	}
}
