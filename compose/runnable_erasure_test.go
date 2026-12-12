package compose

import (
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"hino/schema"
)

type erasureOption struct {
	Offset int
}

func newErasurePacker() *runnablePacker[
	string, int, erasureOption,
] {
	return &runnablePacker[
		string, int, erasureOption,
	]{
		i: func(
			ctx context.Context,
			input string,
			opts ...erasureOption,
		) (int, error) {
			result := len(input)

			for _, opt := range opts {
				result += opt.Offset
			}

			return result, nil
		},

		t: func(
			ctx context.Context,
			input *schema.StreamReader[string],
			opts ...erasureOption,
		) (*schema.StreamReader[int], error) {
			return schema.StreamReaderWithConvert(
				input,
				func(chunk string) (int, error) {
					result := len(chunk)

					for _, opt := range opts {
						result += opt.Offset
					}

					return result, nil
				},
			), nil
		},
	}
}

func TestComposableRunnableTypes(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	if r.inputType != reflect.TypeFor[string]() ||
		r.outputType != reflect.TypeFor[int]() ||
		r.optionType != reflect.TypeFor[erasureOption]() {
		t.Fatal("incorrect type metadata")
	}

	if r.genericHelper == nil {
		t.Fatal("generic helper missing")
	}
}

func TestComposableRunnableInvoke(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	got, err := r.i(
		context.Background(),
		"hello",
		erasureOption{Offset: 10},
		erasureOption{Offset: 20},
	)

	if err != nil || got != 35 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposableRunnableTransform(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	input := packStreamReader(
		schema.StreamReaderFromArray(
			[]string{"a", "hello"},
		),
	)

	output, err := r.t(
		context.Background(),
		input,
		erasureOption{Offset: 10},
	)

	if err != nil {
		input.close()
		t.Fatal(err)
	}

	sr, ok := unpackStreamReader[int](output)

	if !ok {
		output.close()
		t.Fatal("incorrect output reader")
	}

	got, err := readTestStream(sr)

	if err != nil ||
		!reflect.DeepEqual(got, []int{11, 15}) {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposableRunnableHeterogeneous(t *testing.T) {
	first := newErasurePacker().toComposableRunnable()

	second := (&runnablePacker[
		int, bool, Option,
	]{
		i: func(
			ctx context.Context,
			input int,
			opts ...Option,
		) (bool, error) {
			return input > 3, nil
		},
	}).toComposableRunnable()

	nodes := map[string]*composableRunnable{
		"length": first,
		"check":  second,
	}

	ctx := context.Background()

	result, err := nodes["length"].i(ctx, "hello")

	if err != nil {
		t.Fatal(err)
	}

	result, err = nodes["check"].i(ctx, result)

	if err != nil || result != true {
		t.Fatalf("got %v, %v", result, err)
	}
}

func requireErasurePanic(t *testing.T, fn func()) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()

	fn()
}

func TestComposableRunnableUnexpectedInput(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	requireErasurePanic(t, func() {
		_, _ = r.i(context.Background(), 123)
	})
}

func TestComposableRunnableUnexpectedStream(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	input := packStreamReader(
		schema.StreamReaderFromArray([]int{1}),
	)
	defer input.close()

	requireErasurePanic(t, func() {
		_, _ = r.t(context.Background(), input)
	})
}

func TestComposableRunnableNilInput(t *testing.T) {
	r := (&runnablePacker[
		map[string]any, bool, Option,
	]{
		i: func(
			ctx context.Context,
			input map[string]any,
			opts ...Option,
		) (bool, error) {
			return input == nil, nil
		},
	}).toComposableRunnable()

	got, err := r.i(context.Background(), nil)

	if err != nil || got != true {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposableRunnableInvalidNilInput(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	requireErasurePanic(t, func() {
		_, _ = r.i(context.Background(), nil)
	})
}

func TestComposableRunnableInvalidOption(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	got, err := r.i(
		context.Background(),
		"hello",
		Option{},
	)

	if err == nil || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposableRunnableInvalidStreamOption(t *testing.T) {
	r := newErasurePacker().toComposableRunnable()

	input := packStreamReader(
		schema.StreamReaderFromArray([]string{"a"}),
	)
	defer input.close()

	got, err := r.t(
		context.Background(),
		input,
		Option{},
	)

	if err == nil || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestComposableRunnableErrorPropagation(t *testing.T) {
	expected := errors.New("execution failed")

	r := (&runnablePacker[
		string, string, Option,
	]{
		i: func(
			ctx context.Context,
			input string,
			opts ...Option,
		) (string, error) {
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
	}).toComposableRunnable()

	_, err := r.i(context.Background(), "hello")

	if !errors.Is(err, expected) {
		t.Fatalf("got %v", err)
	}

	input := packStreamReader(
		schema.StreamReaderFromArray([]string{"a"}),
	)

	_, err = r.t(context.Background(), input)

	if !errors.Is(err, expected) {
		t.Fatalf("got %v", err)
	}
}

func TestConvertOption(t *testing.T) {
	got, err := convertOption[erasureOption](
		erasureOption{Offset: 1},
		erasureOption{Offset: 2},
	)

	want := []erasureOption{
		{Offset: 1},
		{Offset: 2},
	}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, %v", got, err)
	}

	empty, err := convertOption[erasureOption]()

	if err != nil || empty != nil {
		t.Fatalf("got %v, %v", empty, err)
	}

	for _, invalid := range []any{Option{}, nil} {
		got, err := convertOption[erasureOption](invalid)

		if err == nil || got != nil {
			t.Fatalf("got %v, %v", got, err)
		}
	}
}

func TestGenericHelperValueChecker(t *testing.T) {
	helper := newGenericHelper[string, int]()

	got, err := helper.inputConverter.invoke("hello")

	if err != nil || got != "hello" {
		t.Fatalf("got %v, %v", got, err)
	}

	if _, err := helper.inputConverter.invoke(123); err == nil {
		t.Fatal("expected type error")
	}

	got, err = helper.outputConverter.invoke(123)

	if err != nil || got != 123 {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestGenericHelperStreamConverter(t *testing.T) {
	helper := newGenericHelper[string, int]()

	input := packStreamReader(
		schema.StreamReaderFromArray(
			[]any{"hello", 123},
		),
	)

	converted := helper.inputConverter.transform(input)

	sr, ok := unpackStreamReader[string](converted)

	if !ok {
		converted.close()
		t.Fatal("incorrect output type")
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got != "hello" {
		t.Fatalf("got %q, %v", got, err)
	}

	_, err = sr.Recv()

	if err == nil ||
		!strings.Contains(err.Error(), "type check") {
		t.Fatalf("expected type error, got %v", err)
	}
}

func TestGenericHelperZeroValue(t *testing.T) {
	helper := newGenericHelper[string, *int]()

	if helper.inputZeroValue() != "" {
		t.Fatal("incorrect input zero")
	}

	got, ok := helper.outputZeroValue().(*int)

	if !ok || got != nil {
		t.Fatal("incorrect typed nil")
	}
}

func TestGenericHelperEmptyStream(t *testing.T) {
	helper := newGenericHelper[string, int]()

	packed := helper.outputEmptyStream()

	sr, ok := unpackStreamReader[int](packed)

	if !ok {
		packed.close()
		t.Fatal("incorrect stream type")
	}

	defer sr.Close()

	got, err := sr.Recv()

	if err != nil || got != 0 {
		t.Fatalf("got %v, %v", got, err)
	}

	if _, err := sr.Recv(); err != io.EOF {
		t.Fatalf("expected EOF, got %v", err)
	}
}
