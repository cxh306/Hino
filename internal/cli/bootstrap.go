package cli

import (
	"fmt"
	"hino/components/model/provider"

	"hino/components/model"
	"hino/components/structured"
	"hino/components/tool"
	"hino/components/tool/builtin"
	"hino/harness/contextmgr"
	"hino/harness/runtime"
	"hino/harness/token"
)

const diagnosticPrompt = `
You are a service diagnostic agent.

Use available tools to investigate service issues.

Requirements:
- Base conclusions on actual tool results.
- Correct invalid tool arguments when possible.
- Do not invent observations.
- Clearly explain missing evidence.
- Respond in the user's language.
`

func BuildAgent(config Config) (*runtime.Agent, error) {
	// 1. 创建模型。
	chatModel, phaseModels, err := buildModels(config)
	if err != nil {
		return nil, err
	}
	if err != nil {
		return nil, fmt.Errorf("build model: %w", err)
	}

	// 2. 创建共享 SchemaRegistry。
	schemaRegistry := structured.NewSchemaRegistry()

	// 3. 创建内置工具。
	tools, err := builtin.NewTools(
		schemaRegistry,
		builtin.Config{
			ConfigRoot: config.ConfigRoot,
			LogRoot:    config.LogRoot,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("build tools: %w", err)
	}

	// 4. 注册工具。
	registry := tool.NewRegistry()

	for _, t := range tools {
		if err := registry.Register(t); err != nil {
			return nil, fmt.Errorf(
				"register tool: %w",
				err,
			)
		}
	}

	// 5. 创建 ContextManager。
	manager, err := contextmgr.NewManager(
		token.NewEstimator(),
		contextmgr.Budget{
			ContextWindow:  config.ContextWindow,
			ReservedOutput: config.MaxOutputTokens,
			SafetyMargin:   256,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"build context manager: %w",
			err,
		)
	}

	// 6. 组装 Agent。
	return runtime.NewAgent(
		chatModel,
		registry,
		tool.ExecutorConfig{
			MaxConcurrent: 4,
		},
		manager,
		schemaRegistry,
		runtime.AgentConfig{
			SystemPrompt:    diagnosticPrompt,
			MaxOutputTokens: config.MaxOutputTokens,
			Temperature:     0,
			Budget: runtime.RunBudget{
				MaxModelCalls: config.MaxModelCalls,
				MaxToolCalls:  config.MaxToolCalls,
			},
			PhaseModels: phaseModels,
		},
	)
}

func buildModels(
	config Config,
) (
	model.ChatModel,
	map[runtime.ModelPhase]model.ChatModel,
	error,
) {
	factory, err := provider.NewBuiltinFactory()
	if err != nil {
		return nil, nil, err
	}

	modelConfig := provider.Config{
		Provider: config.Provider,
		Model:    config.Model,
		BaseURL:  config.BaseURL,
		APIKey:   config.APIKey,
		Timeout:  config.Timeout,
	}

	defaultModel, err := factory.Create(modelConfig)
	if err != nil {
		return nil, nil, err
	}

	phaseModels := make(
		map[runtime.ModelPhase]model.ChatModel,
		len(config.PhaseModels),
	)

	// 当前 CLI 所有阶段共享 Provider 等连接配置，
	// 因此可以按模型名称复用已创建的实例。
	instances := map[string]model.ChatModel{
		config.Model: defaultModel,
	}

	for phase, modelName := range config.PhaseModels {
		if err := validatePhaseModel(phase, modelName); err != nil {
			return nil, nil, err
		}

		chatModel, exists := instances[modelName]

		if !exists {
			phaseConfig := modelConfig
			phaseConfig.Model = modelName

			chatModel, err = factory.Create(phaseConfig)
			if err != nil {
				return nil, nil, fmt.Errorf(
					"create model for phase %q: %w",
					phase,
					err,
				)
			}

			instances[modelName] = chatModel
		}

		phaseModels[runtime.ModelPhase(phase)] = chatModel
	}

	return defaultModel, phaseModels, nil
}
