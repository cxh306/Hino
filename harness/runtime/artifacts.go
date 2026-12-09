package runtime

import (
	"context"
	"fmt"
	"os"
	"slices"

	"hino/components/tool"
	"hino/components/tool/builtin"
	"hino/harness/artifact"
	"hino/harness/contextmgr"
	"hino/schema"
)

// runArtifacts 只在 Run 初始化时构造，DAG 子任务共享同一个实例。
// registry 和 executor 不会在执行过程中被替换。
type runArtifacts struct {
	store    *artifact.LocalStore
	registry *tool.Registry
	executor *tool.Executor
}

func (a *Agent) initRunArtifacts(state *RunState) error {
	if a.config.ArtifactRoot == "" {
		return nil
	}
	registry := a.registry.Clone()
	// 防止覆盖同名业务工具。
	if _, exists := registry.Get(artifact.ReadToolName); exists {
		return fmt.Errorf("%w: %s", tool.ErrDuplicateTool, artifact.ReadToolName)
	}
	store, err := artifact.NewLocalStore(a.config.ArtifactRoot)
	if err != nil {
		return fmt.Errorf("create run artifact store: %w", err)
	}
	// 初始化失败时不遗留空目录。
	ready := false
	defer func() {
		if !ready {
			_ = os.Remove(store.Root())
		}
	}()
	reader, err := builtin.NewReadArtifactTool(a.schemaRegistry, store, a.config.MaxToolResultRunes)
	if err != nil {
		return err
	}
	if err := registry.Register(reader); err != nil {
		return err
	}
	executor, err := tool.NewExecutor(registry, a.executorConfig)
	if err != nil {
		return err
	}
	state.artifacts = &runArtifacts{store: store, registry: registry, executor: executor}
	state.result.ArtifactDir = store.Root()
	ready = true
	return nil
}

func (a *Agent) runToolInfos(state *RunState) []schema.ToolInfo {
	if state.artifacts != nil {
		return state.artifacts.executor.Infos()
	}
	return a.executor.Infos()
}

// recorded 用于 StepRecord，visible 用于 History。
func (a *Agent) prepareToolResults(ctx context.Context, state *RunState, results []schema.ToolResult) (recorded, visible []schema.ToolResult, err error) {
	if state.artifacts == nil {
		return results, contextmgr.ReduceToolResults(results, a.config.MaxToolResultRunes), nil
	}
	offloaded, err := contextmgr.OffloadToolResults(ctx, state.artifacts.store, results, a.config.MaxToolResultRunes)
	for i, result := range offloaded {
		if result.ArtifactID == "" {
			continue
		}
		registered, ok := state.artifacts.registry.Get(result.Name)
		if !ok || !registered.Info().RetainResult {
			continue
		}

		// Keep authoritative evidence from the executor in the run record.
		// The model still sees the bounded preview and artifact reference.
		if recorded == nil {
			recorded = slices.Clone(offloaded)
		}
		recorded[i] = results[i]
	}
	if recorded == nil {
		recorded = offloaded
	}
	if err != nil {
		return recorded, nil, err
	}
	// 结果已带引用/预览，分页 JSON 也已限制长度；不要二次 Reduction。
	return recorded, offloaded, nil
}
