package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"hino/components/tool"
	"hino/harness/artifact"
	"hino/harness/contextmgr"
	"hino/schema"
)

const artifactTestLimit = 512
const artifactTestSecret = "[ERROR] Database connection refused"

var artifactTestContent = strings.Repeat("A", 1000) + artifactTestSecret + strings.Repeat("B", 1000)

type artifactTestLogTool struct{}

func (artifactTestLogTool) Info() schema.ToolInfo {
	return schema.ToolInfo{Name: "read_log", Description: "Read test log", Parameters: json.RawMessage(`{"type":"object","properties":{}}`), ParallelSafe: true}
}
func (artifactTestLogTool) Execute(ctx context.Context, _ string) (string, error) {
	return artifactTestContent, ctx.Err()
}

type artifactTestModelFunc func(context.Context, schema.GenerateRequest) (*schema.GenerateResponse, error)

func (f artifactTestModelFunc) Generate(ctx context.Context, req schema.GenerateRequest) (*schema.GenerateResponse, error) {
	return f(ctx, req)
}

func artifactTestRegistry(t *testing.T) *tool.Registry {
	t.Helper()
	r := tool.NewRegistry()
	if err := r.Register(artifactTestLogTool{}); err != nil {
		t.Fatal(err)
	}
	return r
}

func artifactTestReadCall(id string) schema.ToolCall {
	return schema.ToolCall{ID: "read-page", Name: artifact.ReadToolName, Arguments: fmt.Sprintf(`{"artifact_id":%q,"offset":1000,"limit":40}`, id)}
}

// 不依赖请求到达顺序；对 ReAct、Planned 和 DAG 使用同一个测试模型。
func artifactTestTask(req schema.GenerateRequest) (*schema.GenerateResponse, error) {
	advertised := false
	for _, info := range req.ToolInfo {
		if info.Name == artifact.ReadToolName {
			advertised = true
		}
	}
	if !advertised {
		return nil, errors.New("read_artifact was not advertised")
	}
	var last schema.Message
	for _, m := range req.History {
		if m.Role == schema.RoleTool {
			last = m
		}
	}
	switch last.ToolCallID {
	case "":
		return makeToolResponse(schema.ToolCall{ID: "read-log", Name: "read_log", Arguments: "{}"}), nil
	case "read-log":
		if last.IsError || strings.Contains(last.Content, artifactTestSecret) || utf8.RuneCountInString(last.Content) > artifactTestLimit {
			return nil, errors.New("invalid artifact preview")
		}
		_, after, ok := strings.Cut(last.Content, "Artifact ID: ")
		if !ok {
			return nil, errors.New("missing artifact reference")
		}
		id, _, _ := strings.Cut(after, "\n")
		return makeToolResponse(artifactTestReadCall(id)), nil
	case "read-page":
		var page artifact.Page
		if last.IsError || json.Unmarshal([]byte(last.Content), &page) != nil || !strings.Contains(page.Content, artifactTestSecret) {
			return nil, fmt.Errorf("invalid artifact page: %s", last.Content)
		}
		return makeStopResponse(artifactTestSecret), nil
	default:
		return nil, errors.New("unexpected tool call")
	}
}

func TestAgentArtifactOffloading(t *testing.T) {
	for _, mode := range []string{"react", "planned", "dag", "stream"} {
		t.Run(mode, func(t *testing.T) {
			registry := artifactTestRegistry(t)
			mock := artifactTestModelFunc(func(_ context.Context, req schema.GenerateRequest) (*schema.GenerateResponse, error) {
				if req.ResponseFormat != nil {
					switch req.ResponseFormat.Name {
					case "task_plan":
						return makeStopResponse(`{"steps":["read logs"]}`), nil
					case "dag_plan":
						return makeStopResponse(`{"tasks":[{"id":"A","goal":"read logs","depends_on":[]}]}`), nil
					case "verification":
						if strings.Contains(req.History[1].Content, artifactTestContent) {
							return nil, errors.New("raw evidence leaked into verification")
						}
						return makeStopResponse(`{"passed":true,"feedback":""}`), nil
					default:
						return nil, errors.New("unexpected response format")
					}
				}
				if len(req.ToolInfo) == 0 {
					if strings.Contains(req.History[1].Content, artifactTestContent) {
						return nil, errors.New("raw evidence leaked into synthesis")
					}
					return makeStopResponse(artifactTestSecret), nil
				}
				return artifactTestTask(req)
			})
			a := newTestAgent(t, mock, registry, RunBudget{MaxModelCalls: 20, MaxToolCalls: 2}, 8192)
			a.config.ArtifactRoot = t.TempDir()
			a.config.MaxToolResultRunes = artifactTestLimit
			var result RunResult
			var err error
			switch mode {
			case "react":
				result, err = a.Run(context.Background(), "run-artifact", "diagnose")
			case "planned":
				r, e := a.RunPlanned(context.Background(), "run-artifact", "diagnose")
				result, err = r.RunResult, e
			case "dag":
				r, e := a.RunDAG(context.Background(), "run-artifact", "diagnose")
				result, err = r.RunResult, e
			case "stream":
				events, results := a.RunStream(context.Background(), "run-artifact", "diagnose")
				for range events {
				}
				r := <-results
				result, err = r.Result, r.Err
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.Status != RunSucceeded || result.Answer != artifactTestSecret || result.ToolCalls != 2 || result.ArtifactDir == "" {
				t.Fatalf("status=%s answer=%q toolcalls=%d dir=%q", result.Status, result.Answer, result.ToolCalls, result.ArtifactDir)
			}
			expectedCalls := 3
			if mode == "planned" || mode == "dag" {
				expectedCalls = 6
			}
			if result.ModelCalls != expectedCalls {
				t.Fatal("wrong model calls", result.ModelCalls)
			}
			count := 0
			for _, step := range result.Steps {
				for _, tr := range step.ToolResults {
					count++
					if utf8.RuneCountInString(tr.Content) > artifactTestLimit {
						t.Fatal("oversized evidence")
					}
					switch tr.Name {
					case "read_log":
						if tr.ArtifactID == "" {
							t.Fatal("missing ID")
						}
						raw, e := os.ReadFile(filepath.Join(result.ArtifactDir, tr.ArtifactID))
						if e != nil || string(raw) != artifactTestContent {
							t.Fatal("raw artifact not saved", e)
						}
					case artifact.ReadToolName:
						if tr.ArtifactID != "" || !json.Valid([]byte(tr.Content)) {
							t.Fatal("page JSON damaged or re-offloaded")
						}
					default:
						t.Fatal("unexpected tool")
					}
				}
			}
			if count != 2 {
				t.Fatal("wrong step result count")
			}
			if _, ok := registry.Get(artifact.ReadToolName); ok {
				t.Fatal("global registry polluted")
			}
		})
	}
}

func TestArtifactRunIsolationAndDAGSharing(t *testing.T) {
	a := newTestAgent(t, &scriptedModel{}, artifactTestRegistry(t), RunBudget{MaxModelCalls: 20, MaxToolCalls: 5}, 8192)
	a.config.ArtifactRoot = t.TempDir()
	a.config.MaxToolResultRunes = artifactTestLimit
	first, err := a.startRun("same-id", "first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.startRun("same-id", "second")
	if err != nil {
		t.Fatal(err)
	}
	child, err := newTaskRunState(first, "A", []schema.Message{schema.UserMessage("read")})
	if err != nil {
		t.Fatal(err)
	}
	if first.artifacts != child.artifacts || first.artifacts == second.artifacts || first.result.ArtifactDir == second.result.ArtifactDir {
		t.Fatal("incorrect artifact scope")
	}
	ctx := context.Background()
	raw, err := first.artifacts.store.Save(ctx, artifactTestContent)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		state   *RunState
		wantErr bool
	}{{child, false}, {second, true}} {
		results, err := a.executeToolBatch(ctx, tt.state, []schema.ToolCall{artifactTestReadCall(raw.ID)})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].IsError != tt.wantErr {
			t.Fatalf("results=%+v", results)
		}
		if !tt.wantErr && !strings.Contains(results[0].Content, artifactTestSecret) {
			t.Fatal("child could not read parent artifact")
		}
	}
}

func TestArtifactOffloadingFailurePreservesStep(t *testing.T) {
	mock := &scriptedModel{steps: []modelStep{{response: makeToolResponse(schema.ToolCall{ID: "read-log", Name: "read_log", Arguments: "{}"})}}}
	a := newTestAgent(t, mock, artifactTestRegistry(t), RunBudget{MaxModelCalls: 20, MaxToolCalls: 1}, 8192)
	a.config.ArtifactRoot = t.TempDir()
	a.config.MaxToolResultRunes = artifactTestLimit
	state, err := a.startRun("failure", "diagnose")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(state.result.ArtifactDir); err != nil {
		t.Fatal(err)
	}
	request := a.newRequest(state.result.History, a.runToolInfos(state))
	_, _, err = a.executeTurn(context.Background(), state, request, true, PhaseReAct)
	if err == nil {
		t.Fatal("expected storage error")
	}
	if len(state.result.Steps) != 1 || len(state.result.Steps[0].ToolResults) != 1 || state.result.Steps[0].ToolResults[0].Content != artifactTestContent {
		t.Fatal("raw evidence lost")
	}
}

func TestArtifactDisabledPreservesReduction(t *testing.T) {
	a := newTestAgent(t, &scriptedModel{}, artifactTestRegistry(t), RunBudget{MaxModelCalls: 20, MaxToolCalls: 1}, 8192)
	a.config.MaxToolResultRunes = artifactTestLimit
	state, err := a.startRun("disabled", "diagnose")
	if err != nil {
		t.Fatal(err)
	}
	if state.artifacts != nil || state.result.ArtifactDir != "" {
		t.Fatal("offloading unexpectedly enabled")
	}
	original := []schema.ToolResult{{Name: "read_log", Content: artifactTestContent}}
	recorded, visible, err := a.prepareToolResults(context.Background(), state, original)
	if err != nil {
		t.Fatal(err)
	}
	if recorded[0] != original[0] || !strings.Contains(visible[0].Content, contextmgr.TruncationMarker) || visible[0].ArtifactID != "" {
		t.Fatal("reduction-only compatibility broken")
	}
}

// DAG 真实依赖链：上游返回引用，下游通过工具读取同一个 Run 的原文。
func TestDAGArtifactDependencyRead(t *testing.T) {
	registry := artifactTestRegistry(t)
	mock := artifactTestModelFunc(func(_ context.Context, req schema.GenerateRequest) (*schema.GenerateResponse, error) {
		if req.ResponseFormat != nil {
			switch req.ResponseFormat.Name {
			case "dag_plan":
				return makeStopResponse(`{"tasks":[{"id":"A","goal":"read logs","depends_on":[]},{"id":"B","goal":"retrieve omitted evidence","depends_on":["A"]}]}`), nil
			case "verification":
				return makeStopResponse(`{"passed":true,"feedback":""}`), nil
			}
			return nil, errors.New("unexpected schema")
		}
		if len(req.ToolInfo) == 0 {
			return makeStopResponse(artifactTestSecret), nil
		}
		var task struct {
			TaskID       string                   `json:"task_id"`
			Dependencies map[string]DAGTaskResult `json:"dependencies"`
		}
		var last schema.Message
		for _, m := range req.History {
			if m.Role == schema.RoleUser {
				_ = json.Unmarshal([]byte(m.Content), &task)
			}
			if m.Role == schema.RoleTool {
				last = m
			}
		}
		switch task.TaskID {
		case "A":
			if last.ToolCallID == "" {
				return makeToolResponse(schema.ToolCall{ID: "a-log", Name: "read_log", Arguments: "{}"}), nil
			}
			_, rest, ok := strings.Cut(last.Content, "Artifact ID: ")
			if !ok {
				return nil, errors.New("missing reference")
			}
			id, _, _ := strings.Cut(rest, "\n")
			return makeStopResponse(id), nil
		case "B":
			if last.ToolCallID == "" {
				return makeToolResponse(artifactTestReadCall(task.Dependencies["A"].Answer)), nil
			}
			var page artifact.Page
			if last.IsError || json.Unmarshal([]byte(last.Content), &page) != nil || !strings.Contains(page.Content, artifactTestSecret) {
				return nil, errors.New("child could not retrieve omitted evidence")
			}
			return makeStopResponse(artifactTestSecret), nil
		}
		return nil, errors.New("unknown task")
	})
	a := newTestAgent(t, mock, registry, RunBudget{MaxModelCalls: 20, MaxToolCalls: 2}, 8192)
	a.config.ArtifactRoot = t.TempDir()
	a.config.MaxToolResultRunes = artifactTestLimit
	result, err := a.RunDAG(context.Background(), "cross-task", "diagnose")
	if err != nil {
		t.Fatal(err)
	}
	if result.Tasks["B"].Answer != artifactTestSecret || result.ToolCalls != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestModelEvidenceReductionOnly(t *testing.T) {
	a := &Agent{config: AgentConfig{MaxToolResultRunes: 512}}
	call := schema.ToolCall{ID: "c", Name: "read_log", Arguments: "{}"}
	steps := []StepRecord{{Index: 1, Message: makeToolResponse(call).Message, ToolResults: []schema.ToolResult{{CallID: call.ID, Name: call.Name, Content: artifactTestContent}}}}
	evidence := a.collectModelEvidence(steps)
	if len(evidence) != 1 || utf8.RuneCountInString(evidence[0].Result.Content) > 512 || !strings.Contains(evidence[0].Result.Content, contextmgr.TruncationMarker) {
		t.Fatal("model evidence was not reduced")
	}
	if steps[0].ToolResults[0].Content != artifactTestContent {
		t.Fatal("original evidence changed")
	}
}
