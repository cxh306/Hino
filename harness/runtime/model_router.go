package runtime

import (
	"errors"
	"fmt"
	"maps"

	"hino/components/model"
)

var (
	ErrNilDefaultModel = errors.New("default model is nil")
	ErrNilPhaseModel   = errors.New("phase model is nil")
	ErrInvalidPhase    = errors.New("invalid model phase")
)

type PhaseModelRouter struct {
	defaultModel model.ChatModel
	overrides    map[ModelPhase]model.ChatModel
}

func NewPhaseModelRouter(
	defaultModel model.ChatModel,
	overrides map[ModelPhase]model.ChatModel,
) (*PhaseModelRouter, error) {
	if defaultModel == nil {
		return nil, ErrNilDefaultModel
	}

	for phase, chatModel := range overrides {
		if !isValidModelPhase(phase) {
			return nil, fmt.Errorf(
				"%w: %q",
				ErrInvalidPhase,
				phase,
			)
		}

		if chatModel == nil {
			return nil, fmt.Errorf(
				"%w: %q",
				ErrNilPhaseModel,
				phase,
			)
		}
	}

	return &PhaseModelRouter{
		defaultModel: defaultModel,
		overrides:    maps.Clone(overrides),
	}, nil
}

func (r *PhaseModelRouter) Resolve(
	phase ModelPhase,
) (model.ChatModel, error) {
	if !isValidModelPhase(phase) {
		return nil, fmt.Errorf(
			"%w: %q",
			ErrInvalidPhase,
			phase,
		)
	}

	if chatModel, ok := r.overrides[phase]; ok {
		return chatModel, nil
	}

	return r.defaultModel, nil
}

func isValidModelPhase(phase ModelPhase) bool {
	switch phase {
	case PhaseReAct,
		PhasePlanning,
		PhaseTask,
		PhaseSynthesis,
		PhaseVerify,
		PhaseReplan,
		PhaseSummary:
		return true

	default:
		return false
	}
}

func (p ModelPhase) IsValid() bool {
	return isValidModelPhase(p)
}
