package tool

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hino/schema"
)

type executorMockTool struct {
	info    schema.ToolInfo
	execute func(context.Context, string) (string, error)
}

func (t *executorMockTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	q := t.info.Clone()
	return &q, nil
}

func (t *executorMockTool) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...Option) (string, error) {
	return t.execute(ctx, argumentsInJSON)
}

func newExecutorMockTool(
	name string,
	parallelSafe bool,
	execute func(context.Context, string) (string, error),
) *executorMockTool {
	return &executorMockTool{
		info: schema.ToolInfo{
			Name:         name,
			Desc:         "Mock tool",
			ParamsOneOf:  schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}),
			ParallelSafe: parallelSafe,
		},
		execute: execute,
	}
}

func newTestExecutor(
	t *testing.T,
	config ExecutorConfig,
	tools ...InvokableTool,
) *Executor {
	t.Helper()

	registry := NewRegistry()

	for _, tool := range tools {
		if err := registry.Register(context.Background(), tool); err != nil {
			t.Fatal(err)
		}
	}

	executor, err := NewExecutor(registry, config)
	if err != nil {
		t.Fatal(err)
	}

	return executor
}

func mockSuccess(
	ctx context.Context,
	arguments string,
) (string, error) {
	return arguments, nil
}

func makeCalls(name string, count int) []schema.ToolCall {
	calls := make([]schema.ToolCall, count)

	for i := range calls {
		calls[i] = schema.ToolCall{ID: fmt.Sprintf("call_%d", i), Function: schema.FunctionCall{Name: name, Arguments: fmt.Sprintf(`{"index":%d}`, i)}}
	}

	return calls
}

// 1. 正常执行多个工具。
func TestExecutorSuccess(t *testing.T) {
	executor := newTestExecutor(
		t,
		ExecutorConfig{},
		newExecutorMockTool("echo", true, mockSuccess),
	)

	calls := makeCalls("echo", 3)

	results, err := executor.Execute(
		context.Background(),
		calls,
	)
	if err != nil {
		t.Fatal(err)
	}

	want := make([]schema.ToolResult, len(calls))

	for i, call := range calls {
		want[i] = schema.ToolResult{
			CallID:  call.ID,
			Name:    call.Function.Name,
			Content: call.Function.Arguments,
		}
	}

	if !reflect.DeepEqual(results, want) {
		t.Fatalf("got=%+v, want=%+v", results, want)
	}
}

// 2. 未知工具不影响其他工具执行。
func TestExecutorUnknownTool(t *testing.T) {
	executor := newTestExecutor(
		t,
		ExecutorConfig{},
		newExecutorMockTool("echo", true, mockSuccess),
	)

	calls := []schema.ToolCall{
		{ID: "1", Function: schema.FunctionCall{Name: "unknown", Arguments: `{}`}},
		{ID: "2", Function: schema.FunctionCall{Name: "echo", Arguments: `{}`}},
	}

	results, err := executor.Execute(
		context.Background(),
		calls,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !results[0].IsError {
		t.Fatal("unknown tool should fail")
	}

	if results[0].Content != ErrToolNotFound.Error() {
		t.Fatalf("unexpected result: %+v", results[0])
	}

	if results[1].IsError {
		t.Fatal("valid tool should succeed")
	}
}

// 3. 单个工具业务失败不影响其他工具。
func TestExecutorToolError(t *testing.T) {
	failedTool := newExecutorMockTool(
		"failed",
		true,
		func(context.Context, string) (string, error) {
			return "", errors.New("sensitive_internal_error")
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{},
		failedTool,
		newExecutorMockTool("echo", true, mockSuccess),
	)

	results, err := executor.Execute(
		context.Background(),
		[]schema.ToolCall{
			{ID: "1", Function: schema.FunctionCall{Name: "failed", Arguments: `{}`}},
			{ID: "2", Function: schema.FunctionCall{Name: "echo", Arguments: `{}`}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if !results[0].IsError || results[1].IsError {
		t.Fatalf("unexpected results: %+v", results)
	}

	if strings.Contains(
		results[0].Content,
		"sensitive_internal_error",
	) {
		t.Fatal("internal error leaked to model")
	}
}

// 4. 批次校验失败时不能执行任何工具。
func TestExecutorInvalidBatch(t *testing.T) {
	tests := []struct {
		name    string
		calls   []schema.ToolCall
		wantErr error
	}{
		{
			name: "empty_call_id",
			calls: []schema.ToolCall{
				{ID: "1", Function: schema.FunctionCall{Name: "echo"}},
				{ID: "", Function: schema.FunctionCall{Name: "echo"}},
			},
			wantErr: ErrInvalidToolCall,
		},
		{
			name: "empty_tool_name",
			calls: []schema.ToolCall{
				{ID: "1", Function: schema.FunctionCall{Name: "echo"}},
				{ID: "2", Function: schema.FunctionCall{Name: ""}},
			},
			wantErr: ErrInvalidToolCall,
		},
		{
			name: "duplicate_call_id",
			calls: []schema.ToolCall{
				{ID: "1", Function: schema.FunctionCall{Name: "echo"}},
				{ID: "1", Function: schema.FunctionCall{Name: "echo"}},
			},
			wantErr: ErrDuplicateCallID,
		},
		{
			name:    "batch_too_large",
			calls:   makeCalls("echo", 4),
			wantErr: ErrBatchTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var executed atomic.Int64

			mock := newExecutorMockTool(
				"echo",
				true,
				func(
					ctx context.Context,
					args string,
				) (string, error) {
					executed.Add(1)
					return args, nil
				},
			)

			executor := newTestExecutor(
				t,
				ExecutorConfig{MaxBatchSize: 3},
				mock,
			)

			results, err := executor.Execute(
				context.Background(),
				tt.calls,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"err=%v, want=%v",
					err, tt.wantErr,
				)
			}

			if results != nil {
				t.Fatal("expected nil results")
			}

			if executed.Load() != 0 {
				t.Fatal("invalid batch must not execute")
			}
		})
	}
}

// 5. 工具并行执行且不能超过最大并发数。
func TestExecutorConcurrencyLimit(t *testing.T) {
	const (
		total = 8
		limit = 3
	)

	var running atomic.Int64
	var peak atomic.Int64

	started := make(chan struct{}, total)
	release := make(chan struct{})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	mock := newExecutorMockTool(
		"echo",
		true,
		func(
			ctx context.Context,
			args string,
		) (string, error) {
			current := running.Add(1)
			defer running.Add(-1)

			for {
				old := peak.Load()

				if current <= old {
					break
				}

				if peak.CompareAndSwap(old, current) {
					break
				}
			}

			started <- struct{}{}

			select {
			case <-release:
				return args, nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{MaxConcurrent: limit},
		mock,
	)

	done := make(chan error, 1)

	go func() {
		_, err := executor.Execute(
			ctx,
			makeCalls("echo", total),
		)

		done <- err
	}()

	// 等待三个工具同时进入 Handler。
	// 如果 Executor 是串行执行，这里将无法通过。
	for i := 0; i < limit; i++ {
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("tools did not execute concurrently")
		}
	}

	if got := running.Load(); got != limit {
		t.Fatalf("running=%d, want=%d", got, limit)
	}

	// 释放阻塞中的 Handler。
	close(release)

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("executor did not finish")
	}

	if got := peak.Load(); got != limit {
		t.Fatalf("peak=%d, want=%d", got, limit)
	}

	if running.Load() != 0 {
		t.Fatal("tools are still running")
	}
}

// 6. 存在非并发安全工具时，整个批次串行执行。
func TestExecutorSequential(t *testing.T) {
	var (
		mu    sync.Mutex
		order []string
	)

	handler := func(
		ctx context.Context,
		args string,
	) (string, error) {
		mu.Lock()
		order = append(order, args)
		mu.Unlock()

		return args, nil
	}

	executor := newTestExecutor(
		t,
		ExecutorConfig{MaxConcurrent: 4},
		newExecutorMockTool("read", true, handler),
		newExecutorMockTool("write", false, handler),
	)

	_, err := executor.Execute(
		context.Background(),
		[]schema.ToolCall{
			{ID: "1", Function: schema.FunctionCall{Name: "read", Arguments: "first"}},
			{ID: "2", Function: schema.FunctionCall{Name: "write", Arguments: "second"}},
			{ID: "3", Function: schema.FunctionCall{Name: "read", Arguments: "third"}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"first", "second", "third"}

	if !reflect.DeepEqual(order, want) {
		t.Fatalf("order=%v, want=%v", order, want)
	}
}

// 7. 并行执行不能破坏结果顺序。
func TestExecutorResultOrder(t *testing.T) {
	secondReady := make(chan struct{})

	mock := newExecutorMockTool(
		"echo",
		true,
		func(
			ctx context.Context,
			args string,
		) (string, error) {
			switch args {
			case "first":
				select {
				case <-secondReady:
				case <-ctx.Done():
					return "", ctx.Err()
				}

			case "second":
				close(secondReady)
			}

			return args, nil
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{MaxConcurrent: 2},
		mock,
	)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)
	defer cancel()

	results, err := executor.Execute(
		ctx,
		[]schema.ToolCall{
			{ID: "1", Function: schema.FunctionCall{Name: "echo", Arguments: "first"}},
			{ID: "2", Function: schema.FunctionCall{Name: "echo", Arguments: "second"}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 {
		t.Fatal("expected two results")
	}

	if results[0].CallID != "1" ||
		results[0].Content != "first" ||
		results[0].IsError {
		t.Fatalf("unexpected first result: %+v", results[0])
	}

	if results[1].CallID != "2" ||
		results[1].Content != "second" ||
		results[1].IsError {
		t.Fatalf("unexpected second result: %+v", results[1])
	}
}

// 8. Panic 不影响其他工具。
func TestExecutorPanic(t *testing.T) {
	panicTool := newExecutorMockTool(
		"panic_tool",
		true,
		func(context.Context, string) (string, error) {
			panic("sensitive panic message")
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{},
		panicTool,
		newExecutorMockTool("echo", true, mockSuccess),
	)

	results, err := executor.Execute(
		context.Background(),
		[]schema.ToolCall{
			{ID: "1", Function: schema.FunctionCall{Name: "panic_tool"}},
			{ID: "2", Function: schema.FunctionCall{Name: "echo", Arguments: `{}`}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if !results[0].IsError {
		t.Fatal("panic should produce an error result")
	}

	if results[0].Content != ErrToolPanic.Error() {
		t.Fatalf("unexpected result: %+v", results[0])
	}

	if results[1].IsError {
		t.Fatal("other tool should succeed")
	}
}

// 9. 单个工具超时属于工具级错误。
func TestExecutorTimeout(t *testing.T) {
	slowTool := newExecutorMockTool(
		"slow",
		true,
		func(ctx context.Context, args string) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{
			ToolTimeout: 50 * time.Millisecond,
		},
		slowTool,
		newExecutorMockTool("echo", true, mockSuccess),
	)

	results, err := executor.Execute(
		context.Background(),
		[]schema.ToolCall{
			{ID: "1", Function: schema.FunctionCall{Name: "slow"}},
			{ID: "2", Function: schema.FunctionCall{Name: "echo", Arguments: `{}`}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	if !results[0].IsError ||
		!strings.Contains(results[0].Content, "timed out") {
		t.Fatalf("unexpected result: %+v", results[0])
	}

	if results[1].IsError {
		t.Fatal("other tool should succeed")
	}
}

// 10. 父 Context 已取消时，不执行任何工具。
func TestExecutorCanceled(t *testing.T) {
	var executed atomic.Int64

	mock := newExecutorMockTool(
		"echo",
		true,
		func(ctx context.Context, args string) (string, error) {
			executed.Add(1)
			return args, nil
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{},
		mock,
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	results, err := executor.Execute(
		ctx,
		makeCalls("echo", 3),
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}

	if results != nil || executed.Load() != 0 {
		t.Fatal("canceled batch must not execute")
	}
}

// 11. 执行期间取消，停止派发后续任务。
func TestExecutorCanceledDuringExecution(t *testing.T) {
	var executed atomic.Int64

	started := make(chan struct{}, 10)

	mock := newExecutorMockTool(
		"slow",
		true,
		func(ctx context.Context, args string) (string, error) {
			executed.Add(1)
			started <- struct{}{}

			<-ctx.Done()

			return "", ctx.Err()
		},
	)

	executor := newTestExecutor(
		t,
		ExecutorConfig{MaxConcurrent: 2},
		mock,
	)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		results, err := executor.Execute(
			ctx,
			makeCalls("slow", 10),
		)

		if results != nil {
			done <- errors.New("expected nil results")
			return
		}

		done <- err
	}()

	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()

	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-timer.C:
			t.Fatal("workers did not start")
		}
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-timer.C:
		t.Fatal("executor did not stop")
	}

	if got := executed.Load(); got != 2 {
		t.Fatalf("executed=%d, want=2", got)
	}
}

// 12. 空批次。
func TestExecutorEmptyBatch(t *testing.T) {
	executor := newTestExecutor(t, ExecutorConfig{})

	results, err := executor.Execute(
		context.Background(),
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 0 {
		t.Fatal("expected empty results")
	}
}

// 13. 默认配置和非法配置。
func TestNewExecutorConfig(t *testing.T) {
	registry := NewRegistry()

	executor, err := NewExecutor(
		registry,
		ExecutorConfig{},
	)
	if err != nil {
		t.Fatal(err)
	}

	want := ExecutorConfig{
		MaxConcurrent: 4,
		MaxBatchSize:  32,
		ToolTimeout:   30 * time.Second,
	}

	if executor.config != want {
		t.Fatalf("unexpected config: %+v", executor.config)
	}

	configs := []ExecutorConfig{
		{MaxConcurrent: -1},
		{MaxBatchSize: -1},
		{ToolTimeout: -time.Second},
	}

	for _, config := range configs {
		_, err := NewExecutor(registry, config)

		if !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	_, err = NewExecutor(nil, ExecutorConfig{})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("unexpected error: %v", err)
	}
}
