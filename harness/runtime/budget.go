package runtime

import (
	"fmt"
	"sync"
)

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
	mu sync.Mutex

	budget RunBudget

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

func (b *BudgetTracker) consumeModelCallLocked() error {
	if b.remainingModelCalls() <= 0 {
		return fmt.Errorf(
			"%w: %w",
			ErrBudgetExceeded,
			ErrModelBudgetExceeded,
		)
	}

	b.modelCalls++

	return nil
}

func (b *BudgetTracker) AcquireModelCall() (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if err := b.consumeModelCallLocked(); err != nil {
		return 0, err
	}

	return b.modelCalls, nil
}

// ConsumeModelCall 在调用模型之前扣减预算。
func (b *BudgetTracker) ConsumeModelCall() error {
	_, err := b.AcquireModelCall()
	return err
}

func (b *BudgetTracker) consumeToolCallsLocked(n int) error {
	if n < 0 {
		return fmt.Errorf(
			"%w: tool call count cannot be negative",
			ErrInvalidConsumption,
		)
	}

	if n > b.remainingToolCalls() {
		return fmt.Errorf(
			"%w: %w: requested=%d, remaining=%d",
			ErrBudgetExceeded,
			ErrToolBudgetExceeded,
			n,
			b.remainingToolCalls(),
		)
	}

	b.toolCalls += n

	return nil
}

// ConsumeToolCalls 对整个工具批次进行预算准入。
func (b *BudgetTracker) ConsumeToolCalls(n int) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.consumeToolCallsLocked(n)
}

func (b *BudgetTracker) ModelCalls() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.modelCalls
}

func (b *BudgetTracker) ToolCalls() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.toolCalls
}

func (b *BudgetTracker) remainingModelCalls() int {
	return b.budget.MaxModelCalls - b.modelCalls
}

func (b *BudgetTracker) RemainingModelCalls() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.remainingModelCalls()
}

func (b *BudgetTracker) remainingToolCalls() int {
	return b.budget.MaxToolCalls - b.toolCalls
}

func (b *BudgetTracker) RemainingToolCalls() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.remainingToolCalls()
}

func (b *BudgetTracker) Counts() (
	modelCalls int,
	toolCalls int,
) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.modelCalls, b.toolCalls
}
