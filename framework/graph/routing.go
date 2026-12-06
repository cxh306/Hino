package graph

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrEdgeNotFound = errors.New(
		"edge not found",
	)

	ErrEdgeAlreadyResolved = errors.New(
		"edge has already been resolved",
	)

	ErrInvalidRoutingState = errors.New(
		"invalid routing state",
	)

	ErrInvalidRoutingStatus = errors.New(
		"invalid node status for routing",
	)

	ErrConditionEvaluation = errors.New(
		"edge condition evaluation failed",
	)
)

type edgeStatus string

const (
	edgePending  edgeStatus = "pending"
	edgeActive   edgeStatus = "active"
	edgeInactive edgeStatus = "inactive"
)

type routingState struct {
	remaining map[string]int
	edges     map[Edge]edgeStatus
}

func newRoutingState(
	graph *CompiledGraph,
) *routingState {
	state := &routingState{
		remaining: graph.InDegrees(),
		edges:     make(map[Edge]edgeStatus),
	}

	for from, children := range graph.children {
		for _, to := range children {
			state.edges[Edge{
				From: from,
				To:   to,
			}] = edgePending
		}
	}

	return state
}

// edgeResolution 保存尚未提交的条件判断结果。
type edgeResolution struct {
	edge   Edge
	status edgeStatus
}

// resolveOutgoing 解析当前节点的全部出边，
// 返回已经解除所有入边依赖的下游节点。
//
// 先计算全部条件，再统一提交路由状态，
// 避免条件判断失败导致部分出边已经更新。
func (s *routingState) resolveOutgoing(
	ctx context.Context,
	graph *CompiledGraph,
	id string,
	status NodeStatus,
	output any,
) ([]string, error) {
	if status != NodeSucceeded &&
		status != NodeSkipped {
		return nil, fmt.Errorf(
			"%w: node=%q status=%s",
			ErrInvalidRoutingStatus,
			id,
			status,
		)
	}

	if _, exists := graph.nodes[id]; !exists {
		return nil, fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			id,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	children := graph.children[id]

	resolutions := make(
		[]edgeResolution,
		0,
		len(children),
	)

	// 第一阶段：校验出边并计算激活状态。
	for _, child := range children {
		edge := Edge{
			From: id,
			To:   child,
		}

		current, exists := s.edges[edge]
		if !exists {
			return nil, fmt.Errorf(
				"%w: %s -> %s",
				ErrEdgeNotFound,
				edge.From,
				edge.To,
			)
		}

		if current != edgePending {
			return nil, fmt.Errorf(
				"%w: %s -> %s",
				ErrEdgeAlreadyResolved,
				edge.From,
				edge.To,
			)
		}

		degree, exists := s.remaining[child]
		if !exists || degree <= 0 {
			return nil, fmt.Errorf(
				"%w: node=%q remaining=%d",
				ErrInvalidRoutingState,
				child,
				degree,
			)
		}

		if err := ctx.Err(); err != nil {
			return nil, err
		}

		active := false

		// Skipped 节点的所有出边均为 Inactive，
		// 不执行任何条件函数。
		if status == NodeSucceeded {
			condition := graph.conditions[edge]

			if condition == nil {
				active = true
			} else {
				matched, err := condition(
					ctx,
					output,
				)
				if err != nil {
					return nil, fmt.Errorf(
						"%w: %s -> %s: %w",
						ErrConditionEvaluation,
						edge.From,
						edge.To,
						err,
					)
				}

				active = matched
			}
		}

		resolvedStatus := edgeInactive

		if active {
			resolvedStatus = edgeActive
		}

		resolutions = append(
			resolutions,
			edgeResolution{
				edge:   edge,
				status: resolvedStatus,
			},
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 第二阶段：统一提交所有出边的解析结果。
	ready := make([]string, 0)

	for _, resolution := range resolutions {
		edge := resolution.edge

		s.edges[edge] = resolution.status

		// 无论 Active 还是 Inactive，
		// 都表示该入边已经完成解析。
		s.remaining[edge.To]--

		if s.remaining[edge.To] == 0 {
			ready = append(
				ready,
				edge.To,
			)
		}
	}

	return ready, nil
}

// activeDependencies 返回当前节点所有 Active 入边
// 对应的直接上游节点。
func (s *routingState) activeDependencies(
	graph *CompiledGraph,
	id string,
) ([]string, error) {
	degree, exists := s.remaining[id]
	if !exists {
		return nil, fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			id,
		)
	}

	if degree != 0 {
		return nil, fmt.Errorf(
			"%w: node=%q remaining=%d",
			ErrDependencyNotReady,
			id,
			degree,
		)
	}

	dependencies := graph.dependencies[id]

	active := make(
		[]string,
		0,
		len(dependencies),
	)

	for _, dependency := range dependencies {
		edge := Edge{
			From: dependency,
			To:   id,
		}

		status, exists := s.edges[edge]
		if !exists {
			return nil, fmt.Errorf(
				"%w: %s -> %s",
				ErrEdgeNotFound,
				edge.From,
				edge.To,
			)
		}

		switch status {
		case edgeActive:
			active = append(
				active,
				dependency,
			)

		case edgeInactive:
			continue

		case edgePending:
			return nil, fmt.Errorf(
				"%w: %s -> %s",
				ErrDependencyNotReady,
				edge.From,
				edge.To,
			)

		default:
			return nil, fmt.Errorf(
				"%w: edge=%+v status=%s",
				ErrInvalidRoutingState,
				edge,
				status,
			)
		}
	}

	return active, nil
}
