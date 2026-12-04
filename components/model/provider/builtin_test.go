package provider

import (
	"testing"
	"time"

	"hino/components/model"
	"hino/components/model/ollama"
	"hino/components/model/openai"
)

func TestBuiltinFactoryCreateOpenAI(t *testing.T) {
	factory, err := NewBuiltinFactory()
	if err != nil {
		t.Fatal(err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "openai",
		Model:    "gpt-test",
		BaseURL:  "http://127.0.0.1:8080/v1",
		APIKey:   "test-key",
		Timeout:  10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := chatModel.(*openai.OpenAIModel); !ok {
		t.Fatalf("unexpected model type: %T", chatModel)
	}

	if _, ok := chatModel.(model.StreamingChatModel); !ok {
		t.Fatal("model should preserve streaming capability")
	}
}

func TestBuiltinFactoryCreateOllama(t *testing.T) {
	factory, err := NewBuiltinFactory()
	if err != nil {
		t.Fatal(err)
	}

	chatModel, err := factory.Create(Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
		BaseURL:  "http://127.0.0.1:11434/v1",
		Timeout:  10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := chatModel.(*ollama.OllamaModel); !ok {
		t.Fatalf("unexpected model type: %T", chatModel)
	}

	if _, ok := chatModel.(model.StreamingChatModel); !ok {
		t.Fatal("model should preserve streaming capability")
	}
}

func TestBuiltinFactoryMultipleModels(t *testing.T) {
	factory, err := NewBuiltinFactory()
	if err != nil {
		t.Fatal(err)
	}

	first, err := factory.Create(Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
	})
	if err != nil {
		t.Fatal(err)
	}

	second, err := factory.Create(Config{
		Provider: "ollama",
		Model:    "qwen3:14b",
	})
	if err != nil {
		t.Fatal(err)
	}

	if first == second {
		t.Fatal("expected independent model instances")
	}
}
