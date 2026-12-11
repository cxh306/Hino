package tool

import "testing"

type queryOptions struct {
	Limit   int
	Timeout int
}

type fileOptions struct {
	MaxSize int
}

func withQueryLimit(limit int) Option {
	return WrapImplSpecificOptFn(
		func(o *queryOptions) {
			o.Limit = limit
		},
	)
}

func withFileSize(size int) Option {
	return WrapImplSpecificOptFn(
		func(o *fileOptions) {
			o.MaxSize = size
		},
	)
}

func TestToolOptionsEmpty(t *testing.T) {
	got := GetImplSpecificOptions[queryOptions](nil)

	if got == nil || *got != (queryOptions{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestToolOptionsBase(t *testing.T) {
	base := &queryOptions{
		Limit:   10,
		Timeout: 30,
	}

	got := GetImplSpecificOptions(
		base,
		withQueryLimit(20),
	)

	if got != base ||
		got.Limit != 20 ||
		got.Timeout != 30 {
		t.Fatalf("got %+v", got)
	}
}

func TestToolOptionsTypeIsolation(t *testing.T) {
	opts := []Option{
		withQueryLimit(10),
		withFileSize(4096),
		withQueryLimit(20),
		{},
	}

	query := GetImplSpecificOptions[queryOptions](nil, opts...)

	file := GetImplSpecificOptions[fileOptions](nil, opts...)

	if query.Limit != 20 ||
		file.MaxSize != 4096 {
		t.Fatalf(
			"query=%+v, file=%+v",
			query, file,
		)
	}
}

func TestToolOptionsExplicitZero(t *testing.T) {
	got := GetImplSpecificOptions[queryOptions](
		nil,
		withQueryLimit(10),
		withQueryLimit(0),
	)

	if got.Limit != 0 {
		t.Fatal("last option did not win")
	}
}

func TestToolOptionsConcurrentReuse(t *testing.T) {
	opt := withQueryLimit(42)

	for i := 0; i < 16; i++ {
		t.Run("reuse", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				got := GetImplSpecificOptions[queryOptions](nil, opt)

				if got.Limit != 42 {
					t.Fatal("incorrect limit")
				}
			}
		})
	}
}
