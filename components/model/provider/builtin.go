package provider

import (
	"hino/components/model"
	"hino/components/model/ollama"
	"hino/components/model/openai"
)

func NewBuiltinFactory() (*Factory, error) {
	factory := NewFactory()

	if err := factory.Register("openai", createOpenAIModel); err != nil {
		return nil, err
	}

	if err := factory.Register("ollama", createOllamaModel); err != nil {
		return nil, err
	}

	return factory, nil
}

func createOpenAIModel(config Config) (model.ChatModel, error) {
	return openai.NewOpenAIModel(
		openai.Config{
			Model:   config.Model,
			BaseURL: config.BaseURL,
			APIKey:  config.APIKey,
			Timeout: config.Timeout,
		},
	)
}

func createOllamaModel(config Config) (model.ChatModel, error) {
	return ollama.NewOllamaModel(
		ollama.Config{
			Model:   config.Model,
			BaseURL: config.BaseURL,
			Timeout: config.Timeout,
		},
	)
}
