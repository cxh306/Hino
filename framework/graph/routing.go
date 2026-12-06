package graph

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrEdgeNotFound         = errors.New("edge not found")
	ErrEdgeAlreadyResolved  = errors.New("edge already resolved")
	ErrInvalidRoutingState  = errors.New("invalid routing state")
	ErrInvalidRoutingStatus = errors.New("invalid routing status")
	ErrConditionEvaluation  = errors.New("edge condition evaluation failed")
)

type edgeStatus string

const (
	edgePending  edgeStatus = "pending"
	edgeActive   edgeStatus = "active"
	edgeInactive edgeStatus = "inactive"
	edgeBlocked  edgeStatus = "blocked"
	edgeDegraded edgeStatus = "degraded"
)

type routingState struct {
	remaining map[string]int
	edges     map[Edge]edgeStatus
}

type edgeResolution struct {
	edge   Edge
	status edgeStatus
}

type dependencyDecision struct {
	ActiveDependencies  []string
	BlockedDependencies []string
	ShouldExecute       bool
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

// resolveOutgoing 解析节点的所有出边。
//
// 第一阶段计算边状态，第二阶段统一提交。
// 避免条件函数执行失败导致路由状态部分更新。
func (s *routingState) resolveOutgoing(
	ctx context.Context,
	graph *CompiledGraph,
	state NodeState,
	output any,
) ([]string, error) {
	switch state.Status {
	case NodeSucceeded, NodeFailed, NodeSkipped:
	default:
		return nil, fmt.Errorf(
			"%w: node=%q status=%s",
			ErrInvalidRoutingStatus,
			state.ID,
			state.Status,
		)
	}

	if _, exists := graph.nodes[state.ID]; !exists {
		return nil, fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			state.ID,
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	children := graph.children[state.ID]

	resolutions := make(
		[]edgeResolution,
		0,
		len(children),
	)

	// 第一阶段：计算所有出边的状态。
	for _, child := range children {
		edge := Edge{
			From: state.ID,
			To:   child,
		}

		current, exists := s.edges[edge]

		if !exists {
			return nil, fmt.Errorf(
				"%w: %+v",
				ErrEdgeNotFound,
				edge,
			)
		}

		if current != edgePending {
			return nil, fmt.Errorf(
				"%w: %+v",
				ErrEdgeAlreadyResolved,
				edge,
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

		status, err := resolveEdgeStatus(
			ctx,
			graph,
			edge,
			state,
			output,
		)
		if err != nil {
			return nil, err
		}

		resolutions = append(
			resolutions,
			edgeResolution{
				edge:   edge,
				status: status,
			},
		)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 第二阶段：统一提交。
	ready := make([]string, 0)

	for _, resolution := range resolutions {
		edge := resolution.edge

		s.edges[edge] = resolution.status

		// Active、Inactive、Blocked、Degraded
		// 都表示这条入边已经完成解析。
		s.remaining[edge.To]--

		if s.remaining[edge.To] == 0 {
			ready = append(ready, edge.To)
		}
	}

	return ready, nil
}

// resolveEdgeStatus 计算单条出边的状态。
func resolveEdgeStatus(
	ctx context.Context,
	graph *CompiledGraph,
	edge Edge,
	state NodeState,
	output any,
) (edgeStatus, error) {
	// 节点执行失败，或者因强依赖失败而跳过。
	if isDependencyFailed(state) {
		if graph.dependencyTypes[edge] == DependencyWeak {
			return edgeDegraded, nil
		}

		return edgeBlocked, nil
	}

	// 正常的条件分支跳过。
	if state.Status == NodeSkipped {
		return edgeInactive, nil
	}

	// 普通边。
	condition := graph.conditions[edge]

	if condition == nil {
		return edgeActive, nil
	}

	// 条件边，增加 Panic Recovery。
	active, err := evaluateCondition(
		ctx,
		condition,
		output,
	)
	if err != nil {
		return edgePending, fmt.Errorf(
			"%w: %s -> %s: %w",
			ErrConditionEvaluation,
			edge.From,
			edge.To,
			err,
		)
	}

	if active {
		return edgeActive, nil
	}

	return edgeInactive, nil
}

// inspectDependencies 检查所有入边，决定节点能否执行。
func (s *routingState) inspectDependencies(
	graph *CompiledGraph,
	id string,
) (dependencyDecision, error) {
	degree, exists := s.remaining[id]

	if !exists {
		return dependencyDecision{}, fmt.Errorf(
			"%w: %q",
			ErrNodeNotFound,
			id,
		)
	}

	if degree != 0 {
		return dependencyDecision{}, fmt.Errorf(
			"%w: node=%q remaining=%d",
			ErrDependencyNotReady,
			id,
			degree,
		)
	}

	dependencies := graph.dependencies[id]

	decision := dependencyDecision{
		ActiveDependencies:  make([]string, 0, len(dependencies)),
		BlockedDependencies: make([]string, 0),
	}

	hasDegraded := false

	for _, dependency := range dependencies {
		edge := Edge{
			From: dependency,
			To:   id,
		}

		status, exists := s.edges[edge]

		if !exists {
			return dependencyDecision{}, fmt.Errorf(
				"%w: %+v",
				ErrEdgeNotFound,
				edge,
			)
		}

		switch status {
		case edgeActive:
			decision.ActiveDependencies = append(
				decision.ActiveDependencies,
				dependency,
			)

		case edgeBlocked:
			decision.BlockedDependencies = append(
				decision.BlockedDependencies,
				dependency,
			)

		case edgeDegraded:
			hasDegraded = true

		case edgeInactive:
			continue

		case edgePending:
			return dependencyDecision{}, fmt.Errorf(
				"%w: %+v",
				ErrDependencyNotReady,
				edge,
			)

		default:
			return dependencyDecision{}, fmt.Errorf(
				"%w: edge=%+v status=%s",
				ErrInvalidRoutingState,
				edge,
				status,
			)
		}
	}

	decision.ShouldExecute =
		len(decision.BlockedDependencies) == 0 &&
			(len(dependencies) == 0 ||
				len(decision.ActiveDependencies) > 0 ||
				hasDegraded)

	return decision, nil
}

// skipError 区分正常跳过和强依赖失败导致的跳过。
func (d dependencyDecision) skipError(id string) error {
	if len(d.BlockedDependencies) == 0 {
		return nil
	}

	return fmt.Errorf(
		"%w: node=%q dependencies=%v",
		ErrDependencyFailed,
		id,
		d.BlockedDependencies,
	)
}
