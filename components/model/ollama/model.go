package ollama

import (
	"context"
	"time"

	"hino/components/model"
	"hino/components/model/openai"
	"hino/schema"
)

type Config struct {
	BaseURL string
	Model   string
	Timeout time.Duration
}

type OllamaModel struct {
	client *openai.OpenAIModel
}

var _ model.ChatModel = (*OllamaModel)(nil)

func NewOllamaModel(cfg Config) (*OllamaModel, error) {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://localhost:11434/v1"
	}

	if cfg.Timeout == 0 {
		cfg.Timeout = 120 * time.Second
	}

	client, err := openai.NewOpenAIModel(openai.Config{
		BaseURL:         cfg.BaseURL,
		APIKey:          "ollama",
		Model:           cfg.Model,
		Timeout:         cfg.Timeout,
		TokenLimitField: openai.TokenLimitLegacy,
	})
	if err != nil {
		return nil, err
	}

	return &OllamaModel{
		client: client,
	}, nil
}

func (m *OllamaModel) Generate(
	ctx context.Context,
	request schema.GenerateRequest,
) (*schema.GenerateResponse, error) {
	return m.client.Generate(ctx, request)
}
