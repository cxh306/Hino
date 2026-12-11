package ollama

import (
	"hino/schema"
	"time"

	"hino/components/model"
	"hino/components/model/openai"
)

type Config struct {
	BaseURL string
	Model   string
	Timeout time.Duration
}

type OllamaModel struct {
	model.ToolCallingChatModel
}

func openAIConfig(cfg Config) openai.Config {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://localhost:11434/v1"
	}

	if cfg.Timeout == 0 {
		cfg.Timeout = 120 * time.Second
	}

	return openai.Config{
		BaseURL:         cfg.BaseURL,
		APIKey:          "ollama",
		Model:           cfg.Model,
		Timeout:         cfg.Timeout,
		TokenLimitField: openai.TokenLimitLegacy,
	}
}

func NewOllamaModel(cfg Config) (*OllamaModel, error) {
	client, err := openai.NewOpenAIModel(openAIConfig(cfg))
	if err != nil {
		return nil, err
	}

	return &OllamaModel{
		ToolCallingChatModel: client,
	}, nil
}

var _ model.ToolCallingChatModel = (*OllamaModel)(nil)

func (m *OllamaModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	derived, err := m.ToolCallingChatModel.WithTools(tools)
	if err != nil {
		return nil, err
	}
	return &OllamaModel{ToolCallingChatModel: derived}, nil
}
