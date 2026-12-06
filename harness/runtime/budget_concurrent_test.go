package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestBudgetConcurrentAcquire(t *testing.T) {
	tracker, err := NewBudgetTracker(RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  20,
	})
	if err != nil {
		t.Fatal(err)
	}

	const workers = 100

	ids := make(chan int, workers)
	errs := make(chan error, workers)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			id, err := tracker.AcquireModelCall()
			if err != nil {
				errs <- err
				return
			}

			ids <- id
		}()
	}

	wg.Wait()
	close(ids)
	close(errs)

	seen := make(map[int]bool)

	for id := range ids {
		if id < 1 || id > 10 {
			t.Fatalf("invalid model call ID: %d", id)
		}

		if seen[id] {
			t.Fatalf("duplicate model call ID: %d", id)
		}

		seen[id] = true
	}

	failed := 0

	for err := range errs {
		if !errors.Is(err, ErrBudgetExceeded) {
			t.Fatalf("unexpected error: %v", err)
		}

		failed++
	}

	if len(seen) != 10 || failed != 90 {
		t.Fatalf(
			"success=%d failed=%d",
			len(seen),
			failed,
		)
	}

	if tracker.ModelCalls() != 10 {
		t.Fatal("incorrect model call count")
	}

	if tracker.RemainingModelCalls() != 0 {
		t.Fatal("expected exhausted budget")
	}
}

func TestBudgetConcurrentToolCalls(t *testing.T) {
	tracker, err := NewBudgetTracker(RunBudget{
		MaxModelCalls: 10,
		MaxToolCalls:  10,
	})
	if err != nil {
		t.Fatal(err)
	}

	var success atomic.Int32
	var failure atomic.Int32

	var wg sync.WaitGroup

	for i := 0; i < 50; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			// 每次申请三个工具调用额度，
			// 必须全部成功或全部失败。
			if err := tracker.ConsumeToolCalls(3); err != nil {
				failure.Add(1)
				return
			}

			success.Add(1)
		}()
	}

	wg.Wait()

	if success.Load() != 3 {
		t.Fatalf("unexpected success: %d", success.Load())
	}

	if failure.Load() != 47 {
		t.Fatalf("unexpected failure: %d", failure.Load())
	}

	if tracker.ToolCalls() != 9 {
		t.Fatal("incorrect tool call count")
	}

	if tracker.RemainingToolCalls() != 1 {
		t.Fatal("incorrect remaining budget")
	}
}

func TestBudgetConcurrentMixedCalls(t *testing.T) {
	tracker, err := NewBudgetTracker(RunBudget{
		MaxModelCalls: 100,
		MaxToolCalls:  100,
	})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(2)

		go func() {
			defer wg.Done()

			_, err := tracker.AcquireModelCall()
			if err != nil {
				t.Error(err)
			}
		}()

		go func() {
			defer wg.Done()

			if err := tracker.ConsumeToolCalls(1); err != nil {
				t.Error(err)
			}

			_, _ = tracker.Counts()
		}()
	}

	wg.Wait()

	modelCalls, toolCalls := tracker.Counts()

	if modelCalls != 100 || toolCalls != 100 {
		t.Fatalf(
			"model=%d tool=%d",
			modelCalls,
			toolCalls,
		)
	}
}
