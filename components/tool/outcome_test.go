package tool

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"hino/schema"
)

func TestToolOutcomeUnknown(t *testing.T) {
	for _, tc := range []struct {
		name       string
		capability schema.ToolCapability
		failure    error
		panicNow   bool
		timeout    bool
		unknown    bool
	}{
		{name: "read failure", capability: schema.CapabilityRead, failure: errors.New("failure")},
		{name: "write invalid arguments", capability: schema.CapabilityWrite, failure: ErrInvalidArguments},
		{name: "write success", capability: schema.CapabilityWrite},
		{name: "write failure", capability: schema.CapabilityWrite, failure: errors.New("failure"), unknown: true},
		{name: "confirmed not applied", capability: schema.CapabilityWrite, failure: errors.Join(ErrToolExecution, ErrToolNotApplied)},
		{name: "not applied cannot override encoding failure", capability: schema.CapabilityWrite, failure: errors.Join(ErrToolNotApplied, ErrOutputEncode), unknown: true},
		{name: "not applied cannot override cancellation", capability: schema.CapabilityWrite, failure: errors.Join(ErrToolNotApplied, context.Canceled), unknown: true},
		{name: "handler argument error", capability: schema.CapabilityWrite, failure: fmt.Errorf("%w: %w", ErrToolExecution, ErrInvalidArguments), unknown: true},
		{name: "output encoding", capability: schema.CapabilityWrite, failure: ErrOutputEncode, unknown: true},
		{name: "execute timeout", capability: schema.CapabilityExecute, timeout: true, unknown: true},
		{name: "unknown MCP", failure: errors.New("connection lost"), unknown: true},
		{name: "write panic", capability: schema.CapabilityWrite, panicNow: true, unknown: true},
		{name: "read panic", capability: schema.CapabilityRead, panicNow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			mock := newExecutorMockTool("test_tool", false, func(ctx context.Context, _ string) (string, error) {
				n++
				if tc.panicNow {
					panic("failure")
				}
				if tc.timeout {
					<-ctx.Done()
					return "", ctx.Err()
				}
				return "ok", tc.failure
			})
			mock.info.Capability = tc.capability
			config := ExecutorConfig{}
			if tc.timeout {
				config.ToolTimeout = 2 * time.Millisecond
			}
			e := newTestExecutor(t, config, mock)
			results, err := e.Execute(context.Background(), makeCalls("test_tool", 1))
			if err != nil || len(results) != 1 || n != 1 {
				t.Fatalf("results=%+v err=%v calls=%d", results, err, n)
			}
			if results[0].OutcomeUnknown != tc.unknown || results[0].IsError != (tc.failure != nil || tc.panicNow || tc.timeout) {
				t.Fatalf("unexpected result %+v", results[0])
			}
		})
	}
}

func TestToolOutcomeUnknownNotStarted(t *testing.T) {
	p, err := NewModePolicy(ModeApproval)
	if err != nil {
		t.Fatal(err)
	}
	mock := newExecutorMockTool("write", false, func(context.Context, string) (string, error) { t.Fatal("must not execute"); return "", nil })
	mock.info.Capability = schema.CapabilityWrite
	e := newTestExecutor(t, ExecutorConfig{Permission: p, Approve: func(context.Context, schema.ToolInfo, schema.ToolCall) (bool, error) { return false, nil }}, mock)
	results, err := e.Execute(context.Background(), makeCalls("write", 1))
	if err != nil || len(results) != 1 || !results[0].IsError || results[0].OutcomeUnknown {
		t.Fatalf("unexpected result %+v, %v", results, err)
	}
}
