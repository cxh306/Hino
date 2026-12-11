package model

import (
	"reflect"
	"testing"
)

type testOpenAIOptions struct {
	Seed            int
	ReasoningEffort string
}

type testOllamaOptions struct {
	NumCtx int
}

func withTestSeed(seed int) Option {
	return WrapImplSpecificOptFn(
		func(opts *testOpenAIOptions) {
			opts.Seed = seed
		},
	)
}

func withTestReasoningEffort(effort string) Option {
	return WrapImplSpecificOptFn(
		func(opts *testOpenAIOptions) {
			opts.ReasoningEffort = effort
		},
	)
}

func withTestNumCtx(numCtx int) Option {
	return WrapImplSpecificOptFn(
		func(opts *testOllamaOptions) {
			opts.NumCtx = numCtx
		},
	)
}

func TestGetCommonOptions(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithTemperature(0.7),
		WithMaxTokens(2048),
		WithModel("test-model"),
		WithTopP(0.9),
		WithStop([]string{"END", "STOP"}),
	)

	if got.Temperature == nil ||
		*got.Temperature != float32(0.7) {
		t.Fatal("incorrect temperature")
	}

	if got.MaxTokens == nil ||
		*got.MaxTokens != 2048 {
		t.Fatal("incorrect max tokens")
	}

	if got.Model == nil ||
		*got.Model != "test-model" {
		t.Fatal("incorrect model")
	}

	if got.TopP == nil ||
		*got.TopP != float32(0.9) {
		t.Fatal("incorrect top p")
	}

	if !reflect.DeepEqual(
		got.Stop,
		[]string{"END", "STOP"},
	) {
		t.Fatal("incorrect stop words")
	}
}

func TestGetCommonOptionsEmpty(t *testing.T) {
	got := GetCommonOptions(nil)

	if !reflect.DeepEqual(got, &Options{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestGetCommonOptionsBase(t *testing.T) {
	temperature := float32(0.5)
	maxTokens := 1024
	name := "default-model"

	base := &Options{
		Temperature: &temperature,
		MaxTokens:   &maxTokens,
		Model:       &name,
	}

	got := GetCommonOptions(
		base,
		WithTemperature(0.8),
	)

	if got != base {
		t.Fatal("expected original base pointer")
	}

	if *got.Temperature != float32(0.8) {
		t.Fatal("temperature was not overwritten")
	}

	if *got.MaxTokens != 1024 ||
		*got.Model != "default-model" {
		t.Fatal("unrelated defaults were modified")
	}
}

func TestGetCommonOptionsLastWins(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithTemperature(0.5),
		WithTemperature(0.7),
		WithTemperature(0.9),
		WithMaxTokens(1024),
		WithMaxTokens(2048),
	)

	if *got.Temperature != float32(0.9) ||
		*got.MaxTokens != 2048 {
		t.Fatal("last option did not win")
	}
}

func TestGetCommonOptionsExplicitZero(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithTemperature(0),
		WithTopP(0),
		WithMaxTokens(0),
		WithModel(""),
	)

	if got.Temperature == nil ||
		*got.Temperature != 0 {
		t.Fatal("explicit zero temperature lost")
	}

	if got.TopP == nil ||
		*got.TopP != 0 {
		t.Fatal("explicit zero top p lost")
	}

	if got.MaxTokens == nil ||
		*got.MaxTokens != 0 {
		t.Fatal("explicit zero max tokens lost")
	}

	if got.Model == nil ||
		*got.Model != "" {
		t.Fatal("explicit empty model lost")
	}
}

func TestGetCommonOptionsStopOverwrite(t *testing.T) {
	got := GetCommonOptions(
		nil,
		WithStop([]string{"A", "B"}),
		WithStop([]string{"C"}),
	)

	if !reflect.DeepEqual(
		got.Stop,
		[]string{"C"},
	) {
		t.Fatal("stop words should be replaced")
	}

	got = GetCommonOptions(
		got,
		WithStop(nil),
	)

	if got.Stop != nil {
		t.Fatal("stop words were not cleared")
	}
}

func TestWrapImplSpecificOptFn(t *testing.T) {
	called := false

	opt := WrapImplSpecificOptFn(
		func(opts *testOpenAIOptions) {
			called = true
			opts.Seed = 42
		},
	)

	if called {
		t.Fatal("setter executed during wrapping")
	}

	if opt.apply != nil {
		t.Fatal("unexpected common setter")
	}

	fn, ok := opt.implSpecificOptFn.(func(*testOpenAIOptions))

	if !ok {
		t.Fatal("incorrect private setter type")
	}

	base := &testOpenAIOptions{}
	fn(base)

	if !called || base.Seed != 42 {
		t.Fatal("private setter failed")
	}
}

func TestGetImplSpecificOptions(t *testing.T) {
	got := GetImplSpecificOptions[testOpenAIOptions](
		nil,
		withTestSeed(42),
		withTestReasoningEffort("high"),
	)

	want := &testOpenAIOptions{
		Seed:            42,
		ReasoningEffort: "high",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestGetImplSpecificOptionsEmpty(t *testing.T) {
	got := GetImplSpecificOptions[testOpenAIOptions](
		nil,
	)

	if !reflect.DeepEqual(
		got,
		&testOpenAIOptions{},
	) {
		t.Fatalf("got %+v", got)
	}
}

func TestGetImplSpecificOptionsBase(t *testing.T) {
	base := &testOpenAIOptions{
		Seed:            10,
		ReasoningEffort: "medium",
	}

	got := GetImplSpecificOptions(
		base,
		withTestSeed(42),
	)

	if got != base {
		t.Fatal("expected original base pointer")
	}

	if got.Seed != 42 ||
		got.ReasoningEffort != "medium" {
		t.Fatalf("got %+v", got)
	}
}

func TestGetImplSpecificOptionsLastWins(t *testing.T) {
	got := GetImplSpecificOptions[testOpenAIOptions](
		nil,
		withTestSeed(10),
		withTestSeed(20),
		withTestSeed(0),
	)

	if got.Seed != 0 {
		t.Fatal("last option did not win")
	}
}

func TestGetOptionsMixed(t *testing.T) {
	opts := []Option{
		WithTemperature(0.7),
		withTestSeed(42),
		withTestNumCtx(8192),
		WithMaxTokens(2048),
		withTestReasoningEffort("high"),
		withTestSeed(100),
	}

	common := GetCommonOptions(nil, opts...)

	openAI := GetImplSpecificOptions[testOpenAIOptions](
		nil, opts...,
	)

	ollama := GetImplSpecificOptions[testOllamaOptions](
		nil, opts...,
	)

	if common.Temperature == nil ||
		*common.Temperature != float32(0.7) ||
		common.MaxTokens == nil ||
		*common.MaxTokens != 2048 {
		t.Fatal("incorrect common options")
	}

	if openAI.Seed != 100 ||
		openAI.ReasoningEffort != "high" {
		t.Fatalf("openAI = %+v", openAI)
	}

	if ollama.NumCtx != 8192 {
		t.Fatalf("ollama = %+v", ollama)
	}
}

func TestGetOptionsZeroOption(t *testing.T) {
	common := GetCommonOptions(
		nil,
		Option{},
	)

	specific := GetImplSpecificOptions[testOpenAIOptions](
		nil,
		Option{},
	)

	if !reflect.DeepEqual(common, &Options{}) {
		t.Fatalf("common = %+v", common)
	}

	if !reflect.DeepEqual(
		specific,
		&testOpenAIOptions{},
	) {
		t.Fatalf("specific = %+v", specific)
	}
}

func TestGetOptionsCallIsolation(t *testing.T) {
	defaultTemperature := float32(0.5)

	commonDefaults := Options{
		Temperature: &defaultTemperature,
	}

	specificDefaults := testOpenAIOptions{
		Seed: 10,
	}

	// Prepare independent base values.
	commonA := commonDefaults
	commonB := commonDefaults

	specificA := specificDefaults
	specificB := specificDefaults

	GetCommonOptions(
		&commonA,
		WithTemperature(0.8),
	)

	GetCommonOptions(
		&commonB,
		WithTemperature(0.9),
	)

	GetImplSpecificOptions(
		&specificA,
		withTestSeed(20),
	)

	GetImplSpecificOptions(
		&specificB,
		withTestSeed(30),
	)

	if *commonDefaults.Temperature != float32(0.5) ||
		*commonA.Temperature != float32(0.8) ||
		*commonB.Temperature != float32(0.9) {
		t.Fatal("common options leaked across calls")
	}

	if specificDefaults.Seed != 10 ||
		specificA.Seed != 20 ||
		specificB.Seed != 30 {
		t.Fatal("specific options leaked across calls")
	}
}

func TestGetOptionsConcurrentReuse(t *testing.T) {
	opts := []Option{
		WithTemperature(0.7),
		WithMaxTokens(1024),
		withTestSeed(42),
	}

	for i := 0; i < 16; i++ {
		t.Run("reuse", func(t *testing.T) {
			t.Parallel()

			for j := 0; j < 100; j++ {
				common := GetCommonOptions(
					nil, opts...,
				)

				specific := GetImplSpecificOptions[testOpenAIOptions](nil, opts...)

				if *common.Temperature != float32(0.7) ||
					*common.MaxTokens != 1024 ||
					specific.Seed != 42 {
					t.Fatal("incorrect options")
				}
			}
		})
	}
}
