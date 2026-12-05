package graph

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var ErrInvalidNodeTransition = errors.New(
	"invalid node state transition",
)

type NodeStatus string

const (
	NodePending   NodeStatus = "pending"
	NodeRunning   NodeStatus = "running"
	NodeSucceeded NodeStatus = "succeeded"
	NodeFailed    NodeStatus = "failed"
	NodeCanceled  NodeStatus = "canceled"
	NodeSkipped   NodeStatus = "skipped"
)

func (s NodeStatus) IsTerminal() bool {
	switch s {
	case NodeSucceeded,
		NodeFailed,
		NodeCanceled,
		NodeSkipped:
		return true

	default:
		return false
	}
}

type NodeState struct {
	ID         string
	Status     NodeStatus
	StartedAt  time.Time
	FinishedAt time.Time
	Err        error
}

func NewNodeState(id string) NodeState {
	return NodeState{
		ID:     id,
		Status: NodePending,
	}
}

func (s NodeState) Duration() time.Duration {
	if s.StartedAt.IsZero() ||
		s.FinishedAt.IsZero() {
		return 0
	}

	return s.FinishedAt.Sub(s.StartedAt)
}

func (s *NodeState) start() error {
	if s.Status != NodePending {
		return s.transitionError(NodeRunning)
	}

	s.Status = NodeRunning
	s.StartedAt = time.Now()

	return nil
}

func (s *NodeState) finish(
	status NodeStatus,
	err error,
) error {
	switch s.Status {
	case NodePending:
		if status != NodeSkipped {
			return s.transitionError(status)
		}

	case NodeRunning:
		switch status {
		case NodeSucceeded,
			NodeFailed,
			NodeCanceled:
		default:
			return s.transitionError(status)
		}

	default:
		return s.transitionError(status)
	}

	s.Status = status
	s.FinishedAt = time.Now()
	s.Err = err

	return nil
}

func (s NodeState) transitionError(
	target NodeStatus,
) error {
	return fmt.Errorf(
		"%w: node=%q from=%s to=%s",
		ErrInvalidNodeTransition,
		s.ID,
		s.Status,
		target,
	)
}

func newGraphResult(
	graph *CompiledGraph,
) GraphResult {
	size := len(graph.nodes)

	result := GraphResult{
		Outputs: make(
			map[string]any,
			size,
		),
		ExecutionOrder: make(
			[]string,
			0,
			size,
		),
		NodeStates: make(
			map[string]NodeState,
			size,
		),
	}

	for id := range graph.nodes {
		result.NodeStates[id] = NewNodeState(id)
	}

	return result
}

func (r *GraphResult) startNode(id string) error {
	state, exists := r.NodeStates[id]
	if !exists {
		return fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			id,
		)
	}

	if err := state.start(); err != nil {
		return err
	}

	r.NodeStates[id] = state

	return nil
}

func (r *GraphResult) finishNode(
	id string,
	status NodeStatus,
	err error,
) error {
	state, exists := r.NodeStates[id]
	if !exists {
		return fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			id,
		)
	}

	if transitionErr := state.finish(
		status,
		err,
	); transitionErr != nil {
		return transitionErr
	}

	r.NodeStates[id] = state

	return nil
}

func (r *GraphResult) commitNode(
	id string,
	output any,
) error {
	if err := r.finishNode(
		id,
		NodeSucceeded,
		nil,
	); err != nil {
		return err
	}

	r.Outputs[id] = output

	r.ExecutionOrder = append(
		r.ExecutionOrder,
		id,
	)

	return nil
}

// finishUnfinished 在所有 Worker 退出后调用，
// 确保 GraphResult 中不存在非终态节点。
func (r *GraphResult) finishUnfinished() error {
	var resultErr error

	for id, state := range r.NodeStates {
		var err error

		switch state.Status {
		case NodePending:
			err = r.finishNode(
				id,
				NodeSkipped,
				nil,
			)

		case NodeRunning:
			err = r.finishNode(
				id,
				NodeCanceled,
				context.Canceled,
			)

		default:
			continue
		}

		resultErr = errors.Join(resultErr, err)
	}

	return resultErr
}
