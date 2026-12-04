package cli

import (
	"testing"
	"time"

	"hino/components/model"
	"hino/harness/runtime"
)

func TestBuildModels(t *testing.T) {
	config := Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
		BaseURL:  "http://127.0.0.1:11434/v1",
		Timeout:  30 * time.Second,
		PhaseModels: map[string]string{
			"planning":  "qwen3:14b",
			"verify":    "qwen3:14b",
			"replan":    "qwen3:14b",
			"synthesis": "qwen3:8b",
		},
	}

	defaultModel, phaseModels, err := buildModels(config)
	if err != nil {
		t.Fatal(err)
	}

	if defaultModel == nil {
		t.Fatal("expected default model")
	}

	if len(phaseModels) != 4 {
		t.Fatalf(
			"want 4 phase models, got %d",
			len(phaseModels),
		)
	}

	planning := phaseModels[runtime.PhasePlanning]
	verify := phaseModels[runtime.PhaseVerify]
	replan := phaseModels[runtime.PhaseReplan]
	synthesis := phaseModels[runtime.PhaseSynthesis]

	if planning == nil ||
		verify == nil ||
		replan == nil ||
		synthesis == nil {
		t.Fatal("expected all configured phase models")
	}

	if planning == defaultModel {
		t.Fatal("planning should use a different model")
	}

	// 相同模型名称应复用同一个模型实例。
	if planning != verify || planning != replan {
		t.Fatal("same model config should reuse model instance")
	}

	if synthesis != defaultModel {
		t.Fatal("synthesis should reuse default model")
	}

	if _, ok := planning.(model.StreamingChatModel); !ok {
		t.Fatal("planning model lost streaming capability")
	}

	router, err := runtime.NewPhaseModelRouter(
		defaultModel,
		phaseModels,
	)
	if err != nil {
		t.Fatal(err)
	}

	taskModel, err := router.Resolve(runtime.PhaseTask)
	if err != nil {
		t.Fatal(err)
	}

	if taskModel != defaultModel {
		t.Fatal("task should use default model")
	}
}

func TestBuildModelsDefaultOnly(t *testing.T) {
	config := Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
		Timeout:  30 * time.Second,
	}

	defaultModel, phaseModels, err := buildModels(config)
	if err != nil {
		t.Fatal(err)
	}

	if defaultModel == nil {
		t.Fatal("expected default model")
	}

	if len(phaseModels) != 0 {
		t.Fatal("unexpected phase overrides")
	}
}

func TestBuildModelsUnknownProvider(t *testing.T) {
	config := Config{
		Provider: "unknown",
		Model:    "test-model",
	}

	defaultModel, phaseModels, err := buildModels(config)

	if err == nil {
		t.Fatal("expected unknown provider error")
	}

	if defaultModel != nil || phaseModels != nil {
		t.Fatal("expected nil models")
	}
}

func TestBuildModelsInvalidPhase(t *testing.T) {
	config := Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
		PhaseModels: map[string]string{
			"unknown": "qwen3:14b",
		},
	}

	_, _, err := buildModels(config)

	if err == nil {
		t.Fatal("expected invalid phase error")
	}
}

func TestBuildModelsEmptyPhaseModel(t *testing.T) {
	config := Config{
		Provider: "ollama",
		Model:    "qwen3:8b",
		PhaseModels: map[string]string{
			"planning": "",
		},
	}

	_, _, err := buildModels(config)

	if err == nil {
		t.Fatal("expected empty model name error")
	}
}
