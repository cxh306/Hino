package graph

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestNewNodeState(t *testing.T) {
	state := NewNodeState("A")

	if state.ID != "A" {
		t.Fatal("unexpected node ID")
	}

	if state.Status != NodePending {
		t.Fatal("expected pending status")
	}

	if !state.StartedAt.IsZero() ||
		!state.FinishedAt.IsZero() {
		t.Fatal("unexpected timestamps")
	}

	if state.Err != nil {
		t.Fatal("unexpected error")
	}

	if state.Duration() != 0 {
		t.Fatal("unexpected duration")
	}
}

func TestNodeStatusIsTerminal(t *testing.T) {
	tests := []struct {
		status NodeStatus
		want   bool
	}{
		{NodePending, false},
		{NodeRunning, false},
		{NodeSucceeded, true},
		{NodeFailed, true},
		{NodeCanceled, true},
		{NodeSkipped, true},
		{NodeStatus("unknown"), false},
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if tt.status.IsTerminal() != tt.want {
				t.Fatal("unexpected terminal status")
			}
		})
	}
}

func TestNodeStateStart(t *testing.T) {
	state := NewNodeState("A")

	if err := state.start(); err != nil {
		t.Fatal(err)
	}

	if state.Status != NodeRunning {
		t.Fatal("expected running status")
	}

	if state.StartedAt.IsZero() {
		t.Fatal("expected start time")
	}

	if !state.FinishedAt.IsZero() {
		t.Fatal("unexpected finish time")
	}

	if state.Duration() != 0 {
		t.Fatal("running node should have zero duration")
	}
}

func TestNodeStateFinish(t *testing.T) {
	expectedErr := errors.New("node failed")

	tests := []struct {
		name   string
		status NodeStatus
		err    error
	}{
		{
			name:   "succeeded",
			status: NodeSucceeded,
		},
		{
			name:   "failed",
			status: NodeFailed,
			err:    expectedErr,
		},
		{
			name:   "canceled",
			status: NodeCanceled,
			err:    context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := NewNodeState("A")

			if err := state.start(); err != nil {
				t.Fatal(err)
			}

			if err := state.finish(
				tt.status,
				tt.err,
			); err != nil {
				t.Fatal(err)
			}

			if state.Status != tt.status {
				t.Fatalf(
					"want %s, got %s",
					tt.status,
					state.Status,
				)
			}

			if !errors.Is(state.Err, tt.err) {
				t.Fatalf("unexpected error: %v", state.Err)
			}

			if state.FinishedAt.IsZero() {
				t.Fatal("expected finish time")
			}

			if state.FinishedAt.Before(state.StartedAt) {
				t.Fatal("invalid timestamps")
			}

			if !state.Status.IsTerminal() {
				t.Fatal("expected terminal status")
			}
		})
	}
}

func TestNodeStateSkipped(t *testing.T) {
	state := NewNodeState("A")

	if err := state.finish(
		NodeSkipped,
		nil,
	); err != nil {
		t.Fatal(err)
	}

	if state.Status != NodeSkipped {
		t.Fatal("expected skipped status")
	}

	if !state.StartedAt.IsZero() {
		t.Fatal("skipped node should not have start time")
	}

	if state.FinishedAt.IsZero() {
		t.Fatal("expected finish time")
	}

	if state.Duration() != 0 {
		t.Fatal("skipped node should have zero duration")
	}
}

func TestNodeStateInvalidTransition(t *testing.T) {
	statuses := []NodeStatus{
		NodePending,
		NodeRunning,
		NodeSucceeded,
		NodeFailed,
		NodeCanceled,
		NodeSkipped,
	}

	for _, from := range statuses {
		for _, to := range statuses {
			name := string(from) + "_to_" + string(to)

			t.Run(name, func(t *testing.T) {
				state := NodeState{
					ID:     "A",
					Status: from,
				}

				before := state

				var err error

				if to == NodeRunning {
					err = state.start()
				} else {
					err = state.finish(to, nil)
				}

				valid := (from == NodePending &&
					(to == NodeRunning ||
						to == NodeSkipped)) ||
					(from == NodeRunning &&
						(to == NodeSucceeded ||
							to == NodeFailed ||
							to == NodeCanceled))

				if valid {
					if err != nil {
						t.Fatal(err)
					}

					if state.Status != to {
						t.Fatal("status was not updated")
					}

					return
				}

				if !errors.Is(
					err,
					ErrInvalidNodeTransition,
				) {
					t.Fatalf(
						"expected invalid transition, got %v",
						err,
					)
				}

				if !reflect.DeepEqual(state, before) {
					t.Fatal("invalid transition modified state")
				}
			})
		}
	}
}

func TestNodeStateDuration(t *testing.T) {
	start := time.Now()

	state := NodeState{
		ID:         "A",
		Status:     NodeSucceeded,
		StartedAt:  start,
		FinishedAt: start.Add(100 * time.Millisecond),
	}

	if state.Duration() != 100*time.Millisecond {
		t.Fatalf("unexpected duration: %v", state.Duration())
	}
}

func TestGraphResultNodeState(t *testing.T) {
	executor := newTestExecutor(
		t,
		newTestGraph(t),
	)

	result := newGraphResult(executor.graph)

	if len(result.NodeStates) != 4 {
		t.Fatal("expected four node states")
	}

	for _, state := range result.NodeStates {
		if state.Status != NodePending {
			t.Fatal("expected pending status")
		}
	}

	if err := result.startNode("A"); err != nil {
		t.Fatal(err)
	}

	if err := result.commitNode("A", 10); err != nil {
		t.Fatal(err)
	}

	if result.NodeStates["A"].Status != NodeSucceeded {
		t.Fatal("expected succeeded status")
	}

	if result.Outputs["A"] != 10 {
		t.Fatal("unexpected output")
	}

	if !reflect.DeepEqual(
		result.ExecutionOrder,
		[]string{"A"},
	) {
		t.Fatal("unexpected execution order")
	}

	// 重复提交同一个节点应当失败。
	if err := result.commitNode("A", 20); !errors.Is(
		err,
		ErrInvalidNodeTransition,
	) {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Outputs["A"] != 10 {
		t.Fatal("existing output was overwritten")
	}
}

func TestGraphResultFinishUnfinished(t *testing.T) {
	executor := newTestExecutor(
		t,
		newTestGraph(t),
	)

	result := newGraphResult(executor.graph)

	if err := result.startNode("A"); err != nil {
		t.Fatal(err)
	}

	if err := result.commitNode("A", 10); err != nil {
		t.Fatal(err)
	}

	if err := result.startNode("B"); err != nil {
		t.Fatal(err)
	}

	if err := result.finishUnfinished(); err != nil {
		t.Fatal(err)
	}

	assertNodeStatuses(
		t,
		result,
		map[string]NodeStatus{
			"A": NodeSucceeded,
			"B": NodeCanceled,
			"C": NodeSkipped,
			"D": NodeSkipped,
		},
	)
}

func assertNodeStatuses(
	t *testing.T,
	result GraphResult,
	expected map[string]NodeStatus,
) {
	t.Helper()

	if len(result.NodeStates) != len(expected) {
		t.Fatalf(
			"want %d states, got %d",
			len(expected),
			len(result.NodeStates),
		)
	}

	for id, status := range expected {
		state, exists := result.NodeStates[id]
		if !exists {
			t.Fatalf("missing node state: %s", id)
		}

		if state.ID != id || state.Status != status {
			t.Fatalf(
				"node %s: want %s, got %+v",
				id,
				status,
				state,
			)
		}

		if !state.Status.IsTerminal() {
			t.Fatalf("node %s is not terminal", id)
		}

		if state.FinishedAt.IsZero() {
			t.Fatalf("node %s has no finish time", id)
		}

		if status == NodeSkipped {
			if !state.StartedAt.IsZero() {
				t.Fatalf("skipped node %s was started", id)
			}
		} else {
			if state.StartedAt.IsZero() {
				t.Fatalf("node %s has no start time", id)
			}

			if state.Duration() < 0 {
				t.Fatalf("node %s has negative duration", id)
			}
		}

		_, hasOutput := result.Outputs[id]

		if hasOutput != (status == NodeSucceeded) {
			t.Fatalf(
				"node %s: output and status are inconsistent",
				id,
			)
		}

		if status == NodeSucceeded && state.Err != nil {
			t.Fatalf("successful node %s has error", id)
		}
	}
}

// 忽略运行时间及 NodeStates，
// 用于兼容 Commit 37、38 的结果断言。
func sameGraphResultData(a, b GraphResult) bool {
	return reflect.DeepEqual(a.Outputs, b.Outputs) &&
		reflect.DeepEqual(
			a.ExecutionOrder,
			b.ExecutionOrder,
		)
}
