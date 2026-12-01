package runtime

import (
	"errors"
	"testing"
)

func newTestTracker(
	t *testing.T,
	maxModelCalls int,
	maxToolCalls int,
) *BudgetTracker {
	t.Helper()

	tracker, err := NewBudgetTracker(
		RunBudget{
			MaxModelCalls: maxModelCalls,
			MaxToolCalls:  maxToolCalls,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	return tracker
}

func TestRunBudgetValidate(t *testing.T) {
	tests := []struct {
		name    string
		budget  RunBudget
		wantErr bool
	}{
		{"valid", RunBudget{5, 10}, false},
		{"zero_tool_calls", RunBudget{5, 0}, false},
		{"zero_model_calls", RunBudget{0, 10}, true},
		{"negative_model_calls", RunBudget{-1, 10}, true},
		{"negative_tool_calls", RunBudget{5, -1}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.budget.Validate()

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidBudget) {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConsumeModelCall(t *testing.T) {
	tracker := newTestTracker(t, 3, 5)

	for i := 1; i <= 3; i++ {
		if err := tracker.ConsumeModelCall(); err != nil {
			t.Fatal(err)
		}

		if tracker.ModelCalls() != i {
			t.Fatalf(
				"calls=%d, want=%d",
				tracker.ModelCalls(), i,
			)
		}

		if tracker.RemainingModelCalls() != 3-i {
			t.Fatal("unexpected remaining model budget")
		}
	}
}

func TestModelBudgetExceeded(t *testing.T) {
	tracker := newTestTracker(t, 1, 5)

	if err := tracker.ConsumeModelCall(); err != nil {
		t.Fatal(err)
	}

	err := tracker.ConsumeModelCall()

	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrModelBudgetExceeded) {
		t.Fatal("missing specific budget error")
	}

	if tracker.ModelCalls() != 1 {
		t.Fatal("rejected call must not consume budget")
	}
}

func TestConsumeToolCalls(t *testing.T) {
	tracker := newTestTracker(t, 5, 10)

	if err := tracker.ConsumeToolCalls(3); err != nil {
		t.Fatal(err)
	}

	if err := tracker.ConsumeToolCalls(4); err != nil {
		t.Fatal(err)
	}

	if tracker.ToolCalls() != 7 {
		t.Fatal("expected seven tool calls")
	}

	if tracker.RemainingToolCalls() != 3 {
		t.Fatal("expected three remaining calls")
	}
}

// 重点测试：批次预算不足时，不能部分扣减。
func TestToolBudgetExceeded(t *testing.T) {
	tracker := newTestTracker(t, 5, 3)

	if err := tracker.ConsumeToolCalls(2); err != nil {
		t.Fatal(err)
	}

	err := tracker.ConsumeToolCalls(2)

	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if !errors.Is(err, ErrToolBudgetExceeded) {
		t.Fatal("missing specific budget error")
	}

	if tracker.ToolCalls() != 2 {
		t.Fatal("rejected batch must not consume budget")
	}

	if tracker.RemainingToolCalls() != 1 {
		t.Fatal("remaining budget must not change")
	}

	// 剩余预算仍然可以使用。
	if err := tracker.ConsumeToolCalls(1); err != nil {
		t.Fatal(err)
	}

	if tracker.ToolCalls() != 3 {
		t.Fatal("expected three tool calls")
	}
}

func TestZeroToolBudget(t *testing.T) {
	tracker := newTestTracker(t, 5, 0)

	if err := tracker.ConsumeToolCalls(0); err != nil {
		t.Fatal(err)
	}

	err := tracker.ConsumeToolCalls(1)

	if !errors.Is(err, ErrToolBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if tracker.ToolCalls() != 0 {
		t.Fatal("no tool calls should be admitted")
	}
}

func TestNegativeConsumption(t *testing.T) {
	tracker := newTestTracker(t, 5, 10)

	if err := tracker.ConsumeToolCalls(3); err != nil {
		t.Fatal(err)
	}

	err := tracker.ConsumeToolCalls(-1)

	if !errors.Is(err, ErrInvalidConsumption) {
		t.Fatalf("unexpected error: %v", err)
	}

	if tracker.ToolCalls() != 3 {
		t.Fatal("negative consumption changed budget")
	}
}

func TestBudgetIsolation(t *testing.T) {
	first := newTestTracker(t, 5, 10)
	second := newTestTracker(t, 5, 10)

	if err := first.ConsumeModelCall(); err != nil {
		t.Fatal(err)
	}

	if err := first.ConsumeToolCalls(3); err != nil {
		t.Fatal(err)
	}

	if second.ModelCalls() != 0 ||
		second.ToolCalls() != 0 {
		t.Fatal("budget leaked between runs")
	}
}

func TestBudgetIntegerOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)

	tracker := newTestTracker(t, 1, maxInt)

	if err := tracker.ConsumeToolCalls(maxInt); err != nil {
		t.Fatal(err)
	}

	err := tracker.ConsumeToolCalls(1)

	if !errors.Is(err, ErrToolBudgetExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}

	if tracker.ToolCalls() != maxInt {
		t.Fatal("tool call count overflowed")
	}
}
