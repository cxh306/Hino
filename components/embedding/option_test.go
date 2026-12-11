package embedding

import "testing"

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

func TestCommonOptions(t *testing.T) {
	if got := GetCommonOptions(nil); got.Model != nil {
		t.Fatal(got)
	}
	name := "default"
	base := &Options{Model: &name}
	if got := GetCommonOptions(base, WithModel("first"), WrapImplSpecificOptFn(func(o *localOptions) { o.Limit = 1 }), WithModel("")); got != base || got.Model == nil || *got.Model != "" {
		t.Fatal(got)
	}
	opt := WithModel("next")
	if got := GetCommonOptions(nil, opt); *got.Model != "next" {
		t.Fatal(got)
	}
}
