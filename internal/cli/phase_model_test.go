package cli

import (
	"flag"
	"reflect"
	"testing"
)

func TestPhaseModelFlags(t *testing.T) {
	var models PhaseModelFlags

	flags := flag.NewFlagSet(
		"test",
		flag.ContinueOnError,
	)

	flags.Var(&models, "phase-model", "")

	err := flags.Parse([]string{
		"--phase-model", "planning=qwen3:14b",
		"--phase-model", "verify=qwen3:14b",
		"--phase-model", "task=qwen3:8b",
	})
	if err != nil {
		t.Fatal(err)
	}

	expected := PhaseModelFlags{
		"planning": "qwen3:14b",
		"verify":   "qwen3:14b",
		"task":     "qwen3:8b",
	}

	if !reflect.DeepEqual(models, expected) {
		t.Fatalf("want %+v, got %+v", expected, models)
	}
}

func TestPhaseModelFlagsInvalid(t *testing.T) {
	tests := []string{
		"",
		"planning",
		"planning=",
		"planning= ",
		"=qwen3:8b",
		"unknown=qwen3:8b",
	}

	for _, value := range tests {
		t.Run(value, func(t *testing.T) {
			var models PhaseModelFlags

			if err := models.Set(value); err == nil {
				t.Fatal("expected invalid phase-model error")
			}

			if len(models) != 0 {
				t.Fatal("invalid configuration was stored")
			}
		})
	}
}

func TestPhaseModelFlagsDuplicate(t *testing.T) {
	var models PhaseModelFlags

	if err := models.Set("planning=qwen3:14b"); err != nil {
		t.Fatal(err)
	}

	if err := models.Set("planning=qwen3:8b"); err == nil {
		t.Fatal("expected duplicate phase error")
	}

	if models["planning"] != "qwen3:14b" {
		t.Fatal("original configuration was overwritten")
	}
}

func TestPhaseModelFlagsString(t *testing.T) {
	models := PhaseModelFlags{
		"verify":   "qwen3:14b",
		"planning": "qwen3:14b",
		"task":     "qwen3:8b",
	}

	expected := "planning=qwen3:14b,task=qwen3:8b,verify=qwen3:14b"

	if models.String() != expected {
		t.Fatalf(
			"want %q, got %q",
			expected,
			models.String(),
		)
	}
}

func TestParseConfigPhaseModels(t *testing.T) {
	config, err := ParseConfig([]string{
		"--provider", "ollama",
		"--model", "qwen3:8b",
		"--mode", "planned",
		"--phase-model", "planning=qwen3:14b",
		"--phase-model", "verify=qwen3:14b",
		"Analyze service startup failure",
	})
	if err != nil {
		t.Fatal(err)
	}

	expected := map[string]string{
		"planning": "qwen3:14b",
		"verify":   "qwen3:14b",
	}

	if !reflect.DeepEqual(config.PhaseModels, expected) {
		t.Fatalf(
			"want %+v, got %+v",
			expected,
			config.PhaseModels,
		)
	}

	if config.Model != "qwen3:8b" {
		t.Fatal("default model was modified")
	}
}

func TestParseConfigInvalidPhaseModel(t *testing.T) {
	_, err := ParseConfig([]string{
		"--provider", "ollama",
		"--model", "qwen3:8b",
		"--phase-model", "unknown=qwen3:14b",
		"Hello",
	})

	if err == nil {
		t.Fatal("expected invalid phase-model error")
	}
}

func TestParseConfigDuplicatePhaseModel(t *testing.T) {
	_, err := ParseConfig([]string{
		"--provider", "ollama",
		"--model", "qwen3:8b",
		"--phase-model", "planning=qwen3:14b",
		"--phase-model", "planning=qwen3:8b",
		"Hello",
	})

	if err == nil {
		t.Fatal("expected duplicate phase-model error")
	}
}

func TestParseConfigPhaseModelCompatibility(t *testing.T) {
	config, err := ParseConfig([]string{
		"--provider", "ollama",
		"--model", "qwen3:8b",
		"Hello",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(config.PhaseModels) != 0 {
		t.Fatal("unexpected phase model configuration")
	}
}
