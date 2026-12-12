package react

import (
	"context"
	"fmt"
	"reflect"

	"hino/components/model"
	"hino/compose"
	"hino/schema"
)

const (
	modelNodeKey   = "model"
	toolsNodeKey   = "tools"
	defaultMaxStep = 20
)

type AgentConfig struct {
	Model           model.BaseChatModel
	ToolsConfig     compose.ToolsNodeConfig
	MaxStep         int
	MessageModifier MessageModifier
}
type Agent struct {
	runnable compose.Runnable[[]*schema.Message, *schema.Message]
}

func isNilModel(m model.BaseChatModel) bool {
	if m == nil {
		return true
	}
	v := reflect.ValueOf(m)
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}
func bindTools(chatModel model.BaseChatModel, infos []*schema.ToolInfo) (model.BaseChatModel, error) {
	if isNilModel(chatModel) {
		return nil, fmt.Errorf("chat model must not be nil")
	}
	m, ok := chatModel.(model.ToolCallingChatModel)
	if !ok {
		if len(infos) == 0 {
			return chatModel, nil
		}
		return nil, fmt.Errorf("chat model does not support tool calling")
	}
	bound, err := m.WithTools(infos)
	if err != nil {
		return nil, fmt.Errorf("bind model tools: %w", err)
	}
	if isNilModel(bound) {
		return nil, fmt.Errorf("WithTools returned a nil model")
	}
	return bound, nil
}
func modelPostBranchCondition(ctx context.Context, output *schema.Message) (string, error) {
	if output == nil || output.Role != schema.Assistant {
		return "", fmt.Errorf("expected assistant message")
	}
	if len(output.ToolCalls) > 0 {
		return toolsNodeKey, nil
	}
	return compose.END, nil
}
func NewAgent(ctx context.Context, config *AgentConfig) (*Agent, error) {
	if config == nil {
		return nil, fmt.Errorf("agent config must not be nil")
	}
	m := config.Model
	if isNilModel(m) {
		return nil, fmt.Errorf("agent model must not be nil")
	}
	maxStep := config.MaxStep
	if maxStep < 0 {
		return nil, fmt.Errorf("max step must not be negative")
	}
	if maxStep == 0 {
		maxStep = defaultMaxStep
	}
	toolsNode, err := compose.NewToolNode(ctx, &config.ToolsConfig)
	if err != nil {
		return nil, fmt.Errorf("create tools node: %w", err)
	}
	infos, err := toolsNode.ToolInfos(ctx)
	if err != nil {
		return nil, err
	}
	chatModel, err := bindTools(m, infos)
	if err != nil {
		return nil, err
	}
	graph := compose.NewGraph[[]*schema.Message, *schema.Message](compose.WithGenLocalState(newReactState))
	if err := graph.AddChatModelNode(modelNodeKey, chatModel, compose.WithStatePreHandler(newModelPreHandler(config.MessageModifier))); err != nil {
		return nil, fmt.Errorf("add model: %w", err)
	}
	if err := graph.AddToolsNode(toolsNodeKey, toolsNode, compose.WithStatePreHandler(toolsPreHandler)); err != nil {
		return nil, fmt.Errorf("add tools: %w", err)
	}
	if err := graph.AddEdge(compose.START, modelNodeKey); err != nil {
		return nil, err
	}
	if err := graph.AddBranch(modelNodeKey, compose.NewGraphBranch(modelPostBranchCondition, map[string]bool{toolsNodeKey: true, compose.END: true})); err != nil {
		return nil, err
	}
	if err := graph.AddEdge(toolsNodeKey, modelNodeKey); err != nil {
		return nil, err
	}
	runnable, err := graph.Compile(ctx, compose.WithMaxRunSteps(maxStep))
	if err != nil {
		return nil, fmt.Errorf("compile react graph: %w", err)
	}
	return &Agent{runnable: runnable}, nil
}
func (a *Agent) Generate(ctx context.Context, input []*schema.Message, opts ...compose.Option) (*schema.Message, error) {
	return a.runnable.Invoke(ctx, input, opts...)
}
