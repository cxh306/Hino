package cli

import (
	"fmt"
	"sort"
	"strings"

	"hino/harness/runtime"
)

type PhaseModelFlags map[string]string

func (f *PhaseModelFlags) String() string {
	if f == nil {
		return ""
	}

	items := make([]string, 0, len(*f))

	for phase, modelName := range *f {
		items = append(
			items,
			phase+"="+modelName,
		)
	}

	sort.Strings(items)

	return strings.Join(items, ",")
}

func (f *PhaseModelFlags) Set(value string) error {
	phase, modelName, ok := strings.Cut(value, "=")

	if !ok {
		return fmt.Errorf(
			"invalid phase-model %q, expected phase=model",
			value,
		)
	}

	phase = strings.TrimSpace(phase)
	modelName = strings.TrimSpace(modelName)

	if err := validatePhaseModel(phase, modelName); err != nil {
		return err
	}

	if *f == nil {
		*f = make(PhaseModelFlags)
	}

	if _, exists := (*f)[phase]; exists {
		return fmt.Errorf(
			"duplicate phase model: %q",
			phase,
		)
	}

	(*f)[phase] = modelName

	return nil
}

func validatePhaseModel(phase, modelName string) error {
	if !runtime.ModelPhase(phase).IsValid() {
		return fmt.Errorf(
			"invalid model phase: %q",
			phase,
		)
	}

	if strings.TrimSpace(modelName) == "" {
		return fmt.Errorf(
			"model name is required for phase %q",
			phase,
		)
	}

	return nil
}
