package runtime

import (
	"fmt"
	"strings"

	"hino/harness/contextmgr"
	"hino/schema"
)

func validateCheckpoint(doc checkpointDocument, budget RunBudget, system string) error {
	r := doc.Result
	if doc.Version != 1 || (doc.Phase != checkpointReady && doc.Phase != checkpointCompleted) ||
		doc.Budget != budget || budget.Validate() != nil ||
		strings.TrimSpace(doc.Goal) == "" || strings.TrimSpace(r.RunID) == "" ||
		r.StartedAt.IsZero() || r.ArtifactDir != "" || r.Error != "" ||
		r.ModelCalls < 0 || r.ModelCalls > budget.MaxModelCalls ||
		r.ToolCalls < 0 || r.ToolCalls > budget.MaxToolCalls || len(r.Steps) > r.ModelCalls {
		return ErrInvalidCheckpoint
	}
	if doc.Phase == checkpointReady {
		if r.Status != RunRunning || r.Answer != "" || !r.FinishedAt.IsZero() {
			return ErrInvalidCheckpoint
		}
	} else if r.Status != RunSucceeded || strings.TrimSpace(r.Answer) == "" || r.FinishedAt.IsZero() {
		return ErrInvalidCheckpoint
	}
	if r.Usage.InputTokens < 0 || r.Usage.OutputTokens < 0 || r.Usage.CacheReadTokens < 0 || r.Usage.CacheWriteTokens < 0 || r.Usage.ReasoningTokens < 0 {
		return ErrInvalidCheckpoint
	}
	offset := 0
	if strings.TrimSpace(system) != "" {
		if len(r.History) == 0 || r.History[0].Role != schema.RoleSystem || r.History[0].Content != system {
			return fmt.Errorf("%w: system prompt changed", ErrInvalidCheckpoint)
		}
		offset++
	}
	if len(r.History) <= offset || r.History[offset].Role != schema.RoleUser || r.History[offset].Content != doc.Goal {
		return ErrInvalidCheckpoint
	}
	if _, err := contextmgr.PlanSummary(r.History, doc.HasSummary, 1); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidCheckpoint, err)
	}
	// Standalone ReAct: only the original user message; no injected system messages.
	for i, m := range r.History[offset+1:] {
		if m.Role == schema.RoleUser || m.Role == schema.RoleSystem {
			return ErrInvalidCheckpoint
		}
		if m.Role == schema.RoleAssistant && len(m.ToolCalls) == 0 {
			// Only the explicitly tracked summary or completed final answer may
			// be a text-only assistant message at this standalone ReAct boundary.
			isSummary := i == 0 && doc.HasSummary
			isAnswer := doc.Phase == checkpointCompleted && i+offset+1 == len(r.History)-1
			if !isSummary && !isAnswer {
				return ErrInvalidCheckpoint
			}
		}
	}
	toolCount := 0
	for i, step := range r.Steps {
		if step.Index != i+1 || step.TaskID != "" {
			return ErrInvalidCheckpoint
		}
		if err := validateModelResponse(&schema.GenerateResponse{Message: step.Message, FinishReason: step.FinishReason}); err != nil {
			return ErrInvalidCheckpoint
		}
		if err := validateToolResults(step.Message.ToolCalls, step.ToolResults); err != nil {
			return ErrInvalidCheckpoint
		}
		toolCount += len(step.ToolResults)
		for _, tr := range step.ToolResults {
			if tr.ArtifactID != "" || tr.OutcomeUnknown {
				return ErrInvalidCheckpoint
			}
		}
	}
	if toolCount != r.ToolCalls {
		return ErrInvalidCheckpoint
	}
	last := r.History[len(r.History)-1]
	if doc.Phase == checkpointCompleted {
		if last.Role != schema.RoleAssistant || len(last.ToolCalls) != 0 || last.Content != r.Answer || len(r.Steps) == 0 {
			return ErrInvalidCheckpoint
		}
		step := r.Steps[len(r.Steps)-1]
		if step.FinishReason != schema.FinishStop || step.Message.Content != r.Answer {
			return ErrInvalidCheckpoint
		}
	} else if len(r.Steps) != 0 {
		if last.Role != schema.RoleTool || r.Steps[len(r.Steps)-1].FinishReason != schema.FinishToolCalls {
			return ErrInvalidCheckpoint
		}
	} else if doc.HasSummary || len(r.History) != offset+1 || r.ModelCalls != 0 || r.ToolCalls != 0 {
		return ErrInvalidCheckpoint
	}
	return nil
}
