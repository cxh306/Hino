package runtime

import (
	"hino/schema"
	"math"
	"testing"
)

func TestEstimateCostInclusiveUsage(t *testing.T) {
	u := schema.TokenUsage{InputTokens: 8000, OutputTokens: 2000, CacheReadTokens: 3200, CacheWriteTokens: 800, ReasoningTokens: 800}
	r := RunResult{ModelCalls: 1, Usage: u, ModelAttempts: []ModelAttempt{{ModelCall: 1, Component: "react.primary", Usage: u}}}
	rates := map[string]ModelRate{"react.primary": {Model: "example-a", InputUSD: 2, OutputUSD: 8, CacheReadUSD: 0.5, CacheWriteUSD: 3}}
	c, err := r.EstimateCost(rates)
	if err != nil || !c.Complete || c.PricedAttempts != 1 || math.Abs(c.EstimatedUSD-0.028) > 1e-12 {
		t.Fatalf("cost=%+v err=%v", c, err)
	}
	if r.Usage.TotalTokens() != 10000 {
		t.Fatal("usage changed")
	}
}

func TestEstimateCostRetryAndFallback(t *testing.T) {
	u := schema.TokenUsage{InputTokens: 1000000}
	r := RunResult{ModelCalls: 3, Usage: schema.TokenUsage{InputTokens: 3000000}, ModelAttempts: []ModelAttempt{
		{ModelCall: 1, Component: "react.primary", Failed: true, Usage: u},
		{ModelCall: 2, Component: "react.primary", Failed: true, Usage: u},
		{ModelCall: 3, Component: "react.fallback", Usage: u},
	}}
	c, err := r.EstimateCost(map[string]ModelRate{"react.primary": {Model: "a", InputUSD: 2}, "react.fallback": {Model: "b", InputUSD: 5}})
	if err != nil || !c.Complete || c.EstimatedUSD != 9 || c.PricedAttempts != 3 || c.Attempts[2].Model != "b" {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestEstimateCostIncomplete(t *testing.T) {
	u := schema.TokenUsage{InputTokens: 1000000}
	r := RunResult{ModelCalls: 4, Usage: schema.TokenUsage{InputTokens: 3000000}, ModelAttempts: []ModelAttempt{
		{ModelCall: 1, Component: "react.primary", Usage: u},
		{ModelCall: 2, Component: "react.primary", Failed: true},
		{ModelCall: 3, Component: "react.fallback", Usage: u},
	}}
	c, err := r.EstimateCost(map[string]ModelRate{"react.primary": {Model: "local", InputUSD: 0}})
	if err != nil || c.Complete || c.UsageMatches || c.PricedAttempts != 1 || c.MissingUsage != 1 || c.MissingRate != 1 || c.UnobservedAttempts != 1 || c.EstimatedUSD != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	// Old checkpoints with counters but no observation records must not look free.
	c, err = (RunResult{ModelCalls: 2, Usage: u}).EstimateCost(nil)
	if err != nil || c.Complete || c.UnobservedAttempts != 2 {
		t.Fatalf("%+v %v", c, err)
	}
	// Explicit free pricing is distinct from an absent price.
	c, err = (RunResult{ModelCalls: 1, Usage: u, ModelAttempts: []ModelAttempt{{ModelCall: 1, Component: "react.primary", Usage: u}}}).EstimateCost(map[string]ModelRate{"react.primary": {Model: "local"}})
	if err != nil || !c.Complete || c.EstimatedUSD != 0 || c.PricedAttempts != 1 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestEstimateCostInvalid(t *testing.T) {
	for _, u := range []schema.TokenUsage{{InputTokens: -1}, {InputTokens: 10, CacheReadTokens: 8, CacheWriteTokens: 3}, {OutputTokens: 2, ReasoningTokens: 3}, {CacheReadTokens: -1}} {
		r := RunResult{ModelCalls: 1, Usage: u, ModelAttempts: []ModelAttempt{{ModelCall: 1, Usage: u}}}
		if _, err := r.EstimateCost(nil); err == nil {
			t.Fatalf("accepted %+v", u)
		}
	}
	for _, price := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, err := (RunResult{}).EstimateCost(map[string]ModelRate{"react.primary": {Model: "a", InputUSD: price}}); err == nil {
			t.Fatalf("accepted %v", price)
		}
	}
	r := RunResult{ModelCalls: 2, ModelAttempts: []ModelAttempt{{ModelCall: 1}, {ModelCall: 1}}}
	if _, err := r.EstimateCost(nil); err == nil {
		t.Fatal("duplicate call accepted")
	}
}
