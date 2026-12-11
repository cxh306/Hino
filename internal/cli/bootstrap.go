package cli

import (
	"context"
	"fmt"

	"hino/components/model"
	"hino/components/model/ollama"
	"hino/components/model/openai"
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
	chatModel, err := buildModel(config)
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
		if err := registry.Register(
			context.Background(), t,
		); err != nil {
			return nil, fmt.Errorf(
				"register tool: %w", err,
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
		runtime.AgentConfig{
			SystemPrompt:    diagnosticPrompt,
			MaxOutputTokens: config.MaxOutputTokens,
			Temperature:     0,
			Budget: runtime.RunBudget{
				MaxModelCalls: config.MaxModelCalls,
				MaxToolCalls:  config.MaxToolCalls,
			},
		},
		schemaRegistry,
	)
}

func buildModel(config Config) (model.BaseChatModel, error) {
	switch config.Provider {
	case ProviderOpenAI:
		return openai.NewOpenAIModel(
			openai.Config{
				BaseURL: config.BaseURL,
				APIKey:  config.APIKey,
				Model:   config.Model,
				Timeout: config.Timeout,
			},
		)

	case ProviderOllama:
		return ollama.NewOllamaModel(
			ollama.Config{
				BaseURL: config.BaseURL,
				Model:   config.Model,
				Timeout: config.Timeout,
			},
		)

	default:
		return nil, fmt.Errorf(
			"unsupported provider: %s",
			config.Provider,
		)
	}
}
