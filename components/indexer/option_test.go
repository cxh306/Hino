package indexer

import (
	"context"
	"hino/components/embedding"
	"reflect"
	"testing"
)

type localOptions struct {
	Limit int
	Keep  bool
}
type foreignOptions struct{ Limit int }

func TestImplSpecificOptions(t *testing.T) {
	base := &localOptions{Limit: 2, Keep: true}
	opts := []Option{
		{},
		WrapImplSpecificOptFn(func(o *localOptions) { o.Limit = 8 }),
		WrapImplSpecificOptFn(func(o *foreignOptions) { o.Limit = 99 }),
		WrapImplSpecificOptFn(func(o *localOptions) { o.Limit = 0 }),
	}
	if got := GetImplSpecificOptions(base, opts...); got != base || got.Limit != 0 || !got.Keep {
		t.Fatalf("local: %+v", got)
	}
	if got := GetImplSpecificOptions[foreignOptions](nil, opts...); got.Limit != 99 {
		t.Fatalf("foreign: %+v", got)
	}
	if got := GetImplSpecificOptions[localOptions](nil); *got != (localOptions{}) {
		t.Fatalf("empty: %+v", got)
	}
}

type testEmbedder struct{}

func (*testEmbedder) EmbedStrings(context.Context, []string, ...embedding.Option) ([][]float64, error) {
	return nil, nil
}

var _ embedding.Embedder = (*testEmbedder)(nil)

func TestCommonOptions(t *testing.T) {
	if !reflect.DeepEqual(GetCommonOptions(nil), &Options{}) {
		t.Fatal("nonzero defaults")
	}
	emb := &testEmbedder{}
	base := &Options{}
	got := GetCommonOptions(base, WithIndex("docs"), WithSubIndexes([]string{"go", "rust"}), WithEmbedding(emb), WrapImplSpecificOptFn(func(o *localOptions) { o.Limit = 9 }))
	if got != base || *got.Index != "docs" || !reflect.DeepEqual(got.SubIndexes, []string{"go", "rust"}) || got.Embedding != emb {
		t.Fatalf("options: %+v", got)
	}
	got = GetCommonOptions(got, WithSubIndexes([]string{}), WithEmbedding(nil), WithIndex(""))
	if got.SubIndexes == nil || len(got.SubIndexes) != 0 || got.Embedding != nil || *got.Index != "" {
		t.Fatal(got)
	}
	if GetCommonOptions(got, WithSubIndexes(nil)).SubIndexes != nil {
		t.Fatal("nil slice not preserved")
	}
}
