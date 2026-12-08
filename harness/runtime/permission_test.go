package runtime

import (
	"context"
	"testing"

	"hino/components/tool"
	"hino/harness/artifact"
	"hino/schema"
)

// The dynamically created artifact executor must inherit the same policy.
func TestRunArtifactPermission(t *testing.T) {
	for _, allowArtifact := range []bool{false, true} {
		names := []string{"read_log"}
		if allowArtifact {
			names = append(names, artifact.ReadToolName)
		}
		policy, err := tool.NewAllowlist(names)
		if err != nil {
			t.Fatal(err)
		}
		mock := artifactTestModelFunc(func(context.Context, schema.GenerateRequest) (*schema.GenerateResponse, error) {
			return makeStopResponse("ok"), nil
		})
		base := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 20, MaxToolCalls: 5}, 8192)
		cfg := base.config
		cfg.ArtifactRoot = t.TempDir()
		cfg.MaxToolResultRunes = artifactTestLimit
		a, err := NewAgent(mock, base.registry, tool.ExecutorConfig{Permission: policy}, base.contextMgr, base.schemaRegistry, cfg)
		if err != nil {
			t.Fatal(err)
		}
		state, err := a.startRun("run-permission", "diagnose")
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, info := range a.runToolInfos(state) {
			if info.Name == artifact.ReadToolName {
				found = true
			}
		}
		if found != allowArtifact {
			t.Fatal("artifact policy metadata mismatch")
		}
		ref, err := state.artifacts.store.Save(context.Background(), artifactTestContent)
		if err != nil {
			t.Fatal(err)
		}
		results, err := a.executeToolBatch(context.Background(), state, []schema.ToolCall{artifactTestReadCall(ref.ID)})
		if err != nil || len(results) != 1 {
			t.Fatal(results, err)
		}
		if allowArtifact {
			if results[0].IsError {
				t.Fatal(results)
			}
		} else if !results[0].IsError || results[0].Content != tool.ErrPermissionDenied.Error() {
			t.Fatal(results)
		}
	}
}
