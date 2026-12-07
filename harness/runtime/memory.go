package runtime

import (
	"context"
	"fmt"

	"hino/schema"
)

// 每个根 Run 按原始 goal 检索一次，后续执行共享只读快照。
func (a *Agent) loadRunMemory(ctx context.Context, state *RunState, goal string) error {
	if a.memoryStore == nil {
		return nil
	}
	notes, err := a.memoryStore.Search(ctx, goal)
	if err != nil {
		return fmt.Errorf("retrieve memory: %w", err)
	}
	state.memory = notes
	return nil
}

// attachRunMemory 仅在面向任务决策的请求使用记忆。历史记忆不能作为
// Synthesis/Verification 的新证据，也不参与 Rolling Summary。
// 优先保留原请求：如果加入记忆超过预算，减少候选数量直至跳过记忆。
func (a *Agent) attachRunMemory(state *RunState, request schema.GenerateRequest, phase ModelPhase) (schema.GenerateRequest, error) {
	if len(state.memory) == 0 {
		return request, nil
	}
	switch phase {
	case PhaseReAct, PhasePlanning, PhaseTask, PhaseReplan:
	default:
		return request, nil
	}
	return a.contextMgr.WithMemory(request, state.memory)
}
