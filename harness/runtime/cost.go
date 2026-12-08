package runtime

import (
	"fmt"
	"math"
	"strings"

	"hino/schema"
)

// ModelRate is an explicitly configured USD rate per million tokens. It applies
// only to usage where cache read/write are disjoint subsets of input tokens,
// and reasoning tokens are included in output tokens. Zero is a valid rate.
type ModelRate struct {
	Model         string
	InputUSD      float64
	OutputUSD     float64
	CacheReadUSD  float64
	CacheWriteUSD float64
}

type AttemptCost struct {
	ModelCall      int
	Component      string
	Model          string
	Usage          schema.TokenUsage
	EstimatedUSD   float64
	UnpricedReason string
}

type RunCost struct {
	EstimatedUSD       float64 // known subtotal, not a provider invoice
	PricedAttempts     int
	MissingRate        int
	MissingUsage       int
	UnobservedAttempts int // budget-admitted calls without a ModelAttempt
	UsageMatches       bool
	Complete           bool // all recorded/admitted calls covered under the stated pricing assumptions
	Attempts           []AttemptCost
}

func validMoney(v float64) bool { return v >= 0 && !math.IsNaN(v) && !math.IsInf(v, 0) }

func (r ModelRate) validate() error {
	if strings.TrimSpace(r.Model) == "" || !validMoney(r.InputUSD) || !validMoney(r.OutputUSD) || !validMoney(r.CacheReadUSD) || !validMoney(r.CacheWriteUSD) {
		return fmt.Errorf("invalid model rate")
	}
	return nil
}

func validateCostUsage(u schema.TokenUsage) error {
	// Subtract in order instead of adding cache fields, avoiding overflow.
	if u.InputTokens < 0 || u.OutputTokens < 0 || u.CacheReadTokens < 0 || u.CacheWriteTokens < 0 || u.ReasoningTokens < 0 || u.CacheReadTokens > u.InputTokens || u.CacheWriteTokens > u.InputTokens-u.CacheReadTokens || u.ReasoningTokens > u.OutputTokens {
		return fmt.Errorf("usage is inconsistent with inclusive token pricing")
	}
	return nil
}

func (r ModelRate) estimate(u schema.TokenUsage) (float64, error) {
	regular := u.InputTokens - u.CacheReadTokens - u.CacheWriteTokens
	amount := float64(regular)/1e6*r.InputUSD + float64(u.CacheReadTokens)/1e6*r.CacheReadUSD + float64(u.CacheWriteTokens)/1e6*r.CacheWriteUSD + float64(u.OutputTokens)/1e6*r.OutputUSD
	if !validMoney(amount) {
		return 0, fmt.Errorf("nonfinite cost")
	}
	return amount, nil
}

// EstimateCost prices each observed invocation, including unsuccessful ones
// that reported usage. Keys are the logical component names recorded by
// Commit 58, e.g. "react.primary" and "react.fallback". The caller must map
// each key to the model and rates actually used for the whole run, including
// any resumed segments. A component name is not a provider model ID.
// No network lookup, billing action, or runtime budget mutation is performed.
func (r RunResult) EstimateCost(rates map[string]ModelRate) (RunCost, error) {
	var report RunCost
	if r.ModelCalls < 0 || len(r.ModelAttempts) > r.ModelCalls {
		return report, fmt.Errorf("invalid model call count")
	}
	for component, rate := range rates {
		if strings.TrimSpace(component) == "" {
			return report, fmt.Errorf("empty rate component")
		}
		if err := rate.validate(); err != nil {
			return report, fmt.Errorf("rate %q: %w", component, err)
		}
	}
	if err := validateCostUsage(r.Usage); err != nil {
		return report, err
	}
	report.UnobservedAttempts = r.ModelCalls - len(r.ModelAttempts)
	report.Attempts = make([]AttemptCost, 0, len(r.ModelAttempts))
	seen := make(map[int]bool, len(r.ModelAttempts))
	var observed schema.TokenUsage
	for _, a := range r.ModelAttempts {
		if a.ModelCall < 1 || a.ModelCall > r.ModelCalls || seen[a.ModelCall] {
			return RunCost{}, fmt.Errorf("invalid or duplicate model call %d", a.ModelCall)
		}
		seen[a.ModelCall] = true
		if err := validateCostUsage(a.Usage); err != nil {
			return RunCost{}, fmt.Errorf("model call %d: %w", a.ModelCall, err)
		}
		observed.Add(a.Usage)
		line := AttemptCost{ModelCall: a.ModelCall, Component: a.Component, Usage: a.Usage}
		rate, ok := rates[a.Component]
		if ok {
			line.Model = rate.Model
		}
		// ModelAttempt has no usage-presence bit. All-zero usage is ambiguous:
		// it may mean missing usage, not a free request. Fail conservatively.
		if a.Usage == (schema.TokenUsage{}) {
			report.MissingUsage++
			line.UnpricedReason = "usage missing or zero"
		} else if !ok {
			report.MissingRate++
			line.UnpricedReason = "rate not configured"
		} else {
			amount, err := rate.estimate(a.Usage)
			if err != nil {
				return RunCost{}, fmt.Errorf("model call %d: %w", a.ModelCall, err)
			}
			report.EstimatedUSD += amount
			if !validMoney(report.EstimatedUSD) {
				return RunCost{}, fmt.Errorf("nonfinite total cost")
			}
			line.EstimatedUSD = amount
			report.PricedAttempts++
		}
		report.Attempts = append(report.Attempts, line)
	}
	report.UsageMatches = observed == r.Usage
	report.Complete = report.UnobservedAttempts == 0 && report.MissingUsage == 0 && report.MissingRate == 0 && report.UsageMatches
	return report, nil
}
