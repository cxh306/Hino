package contextmgr

import (
	"errors"
	"fmt"
)

var ErrInvalidBudget = errors.New("invalid context budget")

type Budget struct {
	ContextWindow  int
	ReservedOutput int
	SafetyMargin   int
}

func (b Budget) Validate() error {
	if b.ContextWindow <= 0 {
		return fmt.Errorf(
			"%w: context window must be positive",
			ErrInvalidBudget,
		)
	}

	if b.ReservedOutput <= 0 {
		return fmt.Errorf(
			"%w: reserved output must be positive",
			ErrInvalidBudget,
		)
	}

	if b.SafetyMargin < 0 {
		return fmt.Errorf(
			"%w: safety margin cannot be negative",
			ErrInvalidBudget,
		)
	}

	if b.ReservedOutput >= b.ContextWindow ||
		b.SafetyMargin >= b.ContextWindow-b.ReservedOutput {
		return fmt.Errorf(
			"%w: no available input budget",
			ErrInvalidBudget,
		)
	}

	return nil
}

// InputLimit 返回最大输入 Token 数。
// 调用前必须保证 Budget 已通过 Validate。
func (b Budget) InputLimit() int {
	return b.ContextWindow -
		b.ReservedOutput -
		b.SafetyMargin
}

// Resolve 根据本次请求的输出 Token 限制，
// 生成实际生效的 Budget。
func (b Budget) Resolve(maxOutputTokens int) (Budget, error) {
	if maxOutputTokens < 0 {
		return Budget{}, fmt.Errorf(
			"%w: max output tokens cannot be negative",
			ErrInvalidBudget,
		)
	}

	if maxOutputTokens > 0 {
		b.ReservedOutput = maxOutputTokens
	}

	if err := b.Validate(); err != nil {
		return Budget{}, err
	}

	return b, nil
}
