package retriever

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
	index := "default"
	base := &Options{Index: &index}
	got := GetCommonOptions(base, WithSubIndex("docs"), WithTopK(5), WithScoreThreshold(.6), WithEmbedding(emb), WithDSLInfo(map[string]any{"type": "go"}), WithTopK(0), WithScoreThreshold(0), WrapImplSpecificOptFn(func(o *localOptions) { o.Limit = 9 }))
	if got != base || *got.Index != "default" || *got.SubIndex != "docs" || *got.TopK != 0 || *got.ScoreThreshold != 0 || got.Embedding != emb || got.DSLInfo["type"] != "go" {
		t.Fatalf("options: %+v", got)
	}
	got = GetCommonOptions(got, WithIndex("other"), WithSubIndex(""), WithEmbedding(nil), WithDSLInfo(nil))
	if *got.Index != "other" || *got.SubIndex != "" || got.Embedding != nil || got.DSLInfo != nil {
		t.Fatal(got)
	}
}
