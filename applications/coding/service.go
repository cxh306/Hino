package coding

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"hino/framework/compose"
	"hino/framework/runnable"
	"hino/harness/runtime"
	"hino/schema"
)

var ErrVerificationRequired = errors.New("required go test verification not established")

// Request describes a standalone ReAct run. A non-nil OnEvent selects the
// existing streaming API; a failing sink cancels the run and drains events.
type Request struct {
	RunID   string
	Goal    string
	OnEvent func(runtime.AgentEvent) error
}

type Result struct {
	Run           runtime.RunResult
	Evidence      Evidence
	TaskOutcome   TaskOutcome
	RequireGoTest bool
}

func (r Result) VerificationError() error {
	if r.RequireGoTest && r.Evidence.TestStatus != TestPassed {
		return fmt.Errorf("%w: %s", ErrVerificationRequired, r.Evidence.TestStatus)
	}
	return nil
}

// Service expects an Agent built with the trusted coding Profile and its
// permission policy. It owns no Session, queue or additional execution budget.
type Service struct {
	pipeline runnable.Runnable[Request, executionReport]
}

type execution struct {
	run runtime.RunResult
	err error
}
type executionReport struct {
	result Result
	err    error
}

func NewService(agent *runtime.Agent, requireGoTest bool) (*Service, error) {
	if agent == nil {
		return nil, errors.New("coding agent is required")
	}
	plain := runtime.AdaptAgent(agent)
	router := compose.Router(func(_ context.Context, req Request) (string, error) {
		if req.OnEvent != nil {
			return "stream", nil
		}
		return "plain", nil
	}, map[string]runnable.Runnable[Request, execution]{
		"plain": runnable.RunnableFunc[Request, execution](func(ctx context.Context, req Request) (execution, error) {
			result, err := plain.Invoke(ctx, runtime.RunInput{RunID: req.RunID, Goal: req.Goal})
			return execution{result, err}, nil
		}),
		"stream": runnable.RunnableFunc[Request, execution](func(ctx context.Context, req Request) (execution, error) {
			streamCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			events, results := agent.RunStream(streamCtx, req.RunID, req.Goal)
			var sinkErr error
			for event := range events {
				if sinkErr == nil {
					sinkErr = req.OnEvent(event)
					if sinkErr != nil {
						cancel()
					}
				}
			}
			result, ok := <-results
			if !ok {
				return execution{err: errors.Join(sinkErr, errors.New("missing stream result"))}, nil
			}
			return execution{result.Result, errors.Join(result.Err, sinkErr)}, nil
		}),
	})
	// Keep execution errors inside the envelope: Then normally short-circuits
	// on error, but the evidence/report stage must also run after failures.
	execute := runnable.RunnableFunc[Request, execution](func(ctx context.Context, req Request) (execution, error) {
		if requireGoTest && strings.TrimSpace(req.Goal) != "" {
			req.Goal += "\nExplicit completion requirement: obtain an authorized successful go test ./... result after the last code change; if unavailable or denied, report that verification is incomplete. Do not bypass authorization or change tests to hide failures."
		}
		result, err := router.Invoke(ctx, req)
		if err != nil {
			result.err = errors.Join(result.err, err)
		}
		return result, nil
	})
	report := runnable.RunnableFunc[execution, executionReport](func(_ context.Context, x execution) (executionReport, error) {
		batches := make([][]schema.ToolResult, 0, len(x.run.Steps))
		for _, step := range x.run.Steps {
			batches = append(batches, step.ToolResults)
		}
		evidence := collectEvidence(batches)
		result := Result{Run: x.run, Evidence: evidence, RequireGoTest: requireGoTest, TaskOutcome: assessOutcome(evidence, requireGoTest, x.err == nil && x.run.Status == runtime.RunSucceeded)}
		return executionReport{result, x.err}, nil
	})
	return &Service{pipeline: compose.Then(execute, report)}, nil
}

func (s *Service) Run(ctx context.Context, req Request) (Result, error) {
	report, err := s.pipeline.Invoke(ctx, req)
	return report.result, errors.Join(report.err, err)
}
