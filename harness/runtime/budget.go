package runtime

import "fmt"

type RunBudget struct {
	MaxModelCalls int
	MaxToolCalls  int
}

func (b RunBudget) Validate() error {
	if b.MaxModelCalls <= 0 {
		return fmt.Errorf(
			"%w: MaxModelCalls must be positive",
			ErrInvalidBudget,
		)
	}

	if b.MaxToolCalls < 0 {
		return fmt.Errorf(
			"%w: MaxToolCalls cannot be negative",
			ErrInvalidBudget,
		)
	}

	return nil
}

// BudgetTracker 由单次 Run 的所有者管理，不支持并发修改。
type BudgetTracker struct {
	budget     RunBudget
	modelCalls int
	toolCalls  int
}

func NewBudgetTracker(
	budget RunBudget,
) (*BudgetTracker, error) {
	if err := budget.Validate(); err != nil {
		return nil, err
	}

	return &BudgetTracker{
		budget: budget,
	}, nil
}

// ConsumeModelCall 在调用模型之前扣减预算。
func (b *BudgetTracker) ConsumeModelCall() error {
	if b.RemainingModelCalls() <= 0 {
		return fmt.Errorf(
			"%w: %w",
			ErrBudgetExceeded,
			ErrModelBudgetExceeded,
		)
	}

	b.modelCalls++

	return nil
}

// ConsumeToolCalls 对整个工具批次进行预算准入。
func (b *BudgetTracker) ConsumeToolCalls(n int) error {
	if n < 0 {
		return fmt.Errorf(
			"%w: tool call count cannot be negative",
			ErrInvalidConsumption,
		)
	}

	if n > b.RemainingToolCalls() {
		return fmt.Errorf(
			"%w: %w: requested=%d, remaining=%d",
			ErrBudgetExceeded,
			ErrToolBudgetExceeded,
			n,
			b.RemainingToolCalls(),
		)
	}

	b.toolCalls += n

	return nil
}

func (b *BudgetTracker) ModelCalls() int {
	return b.modelCalls
}

func (b *BudgetTracker) ToolCalls() int {
	return b.toolCalls
}

func (b *BudgetTracker) RemainingModelCalls() int {
	return b.budget.MaxModelCalls - b.modelCalls
}

func (b *BudgetTracker) RemainingToolCalls() int {
	return b.budget.MaxToolCalls - b.toolCalls
}
