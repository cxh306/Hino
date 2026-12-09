package tool

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"hino/components/structured"
	"hino/schema"
)

type ExecutorConfig struct {
	MaxConcurrent int
	MaxBatchSize  int
	ToolTimeout   time.Duration
	Permission    *PermissionPolicy
	Approve       ApprovalFunc
}

type Executor struct {
	registry *Registry
	config   ExecutorConfig
}

type executionTask struct {
	call         schema.ToolCall
	tool         Tool
	parallelSafe bool
	decision     Decision
	mayMutate    bool
}

func NewExecutor(
	registry *Registry,
	config ExecutorConfig,
) (*Executor, error) {
	if registry == nil {
		return nil, fmt.Errorf(
			"%w: registry is required",
			ErrInvalidConfig,
		)
	}

	if config.MaxConcurrent < 0 ||
		config.MaxBatchSize < 0 ||
		config.ToolTimeout < 0 {
		return nil, fmt.Errorf(
			"%w: executor config cannot be negative",
			ErrInvalidConfig,
		)
	}

	if config.MaxConcurrent == 0 {
		config.MaxConcurrent = 4
	}

	if config.MaxBatchSize == 0 {
		config.MaxBatchSize = 32
	}

	if config.ToolTimeout == 0 {
		config.ToolTimeout = 30 * time.Second
	}

	return &Executor{
		registry: registry,
		config:   config,
	}, nil
}

// Infos 仅向模型暴露当前策略允许的工具；真正的权限边界在 executeOne。
func (e *Executor) Infos() []schema.ToolInfo {
	infos := e.registry.Infos()
	allowed := make([]schema.ToolInfo, 0, len(infos))
	for _, info := range infos {
		decision := e.config.Permission.Decide(info)
		if decision == Deny {
			continue
		}
		// Interactive requests must not run in parallel within this Run.
		if decision == Ask {
			info.ParallelSafe = false
		}
		allowed = append(allowed, info)
	}
	return allowed
}

// Execute 执行一批 ToolCall，并按照原始调用顺序返回结果。
func (e *Executor) Execute(
	ctx context.Context,
	calls []schema.ToolCall,
) ([]schema.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	// 在任何工具执行之前校验整个批次。
	if err := e.validateCalls(calls); err != nil {
		return nil, err
	}

	if len(calls) == 0 {
		return nil, nil
	}

	tasks := make([]executionTask, len(calls))

	allParallelSafe := true

	// 将 ToolCall 和 Tool 实例绑定。
	for i, call := range calls {
		tasks[i].call = call

		t, ok := e.registry.Get(call.Name)
		if !ok {
			tasks[i].decision = e.config.Permission.Decide(schema.ToolInfo{Name: call.Name})
			continue
		}
		info := t.Info()
		// Registry lookup, not model input, supplies the capability. Bind the
		// decision to the same instance which will actually be executed.
		info.Name = call.Name
		decision := e.config.Permission.Decide(info)
		tasks[i].decision = decision
		if decision == Deny {
			continue
		}
		tasks[i].tool = t
		// Unclassified (including remote MCP) tools are not assumed read-only.
		tasks[i].mayMutate = info.Capability != schema.CapabilityRead
		tasks[i].parallelSafe = info.ParallelSafe && decision != Ask
		if !tasks[i].parallelSafe {
			allParallelSafe = false
		}
	}

	// 只有所有工具都允许并行时，才启动 Worker Pool。
	if allParallelSafe &&
		e.config.MaxConcurrent > 1 &&
		len(tasks) > 1 {
		return e.executeParallel(ctx, tasks)
	}

	return e.executeSequential(ctx, tasks)
}

// validateCalls 校验批次协议，不校验具体工具参数。
func (e *Executor) validateCalls(
	calls []schema.ToolCall,
) error {
	if len(calls) > e.config.MaxBatchSize {
		return fmt.Errorf(
			"%w: got %d, limit %d",
			ErrBatchTooLarge,
			len(calls),
			e.config.MaxBatchSize,
		)
	}

	seen := make(map[string]struct{}, len(calls))

	for i, call := range calls {
		if strings.TrimSpace(call.ID) == "" {
			return fmt.Errorf(
				"%w: empty call id at index %d",
				ErrInvalidToolCall,
				i,
			)
		}

		if strings.TrimSpace(call.Name) == "" {
			return fmt.Errorf(
				"%w: empty tool name at index %d",
				ErrInvalidToolCall,
				i,
			)
		}

		if _, exists := seen[call.ID]; exists {
			return fmt.Errorf(
				"%w: %q",
				ErrDuplicateCallID,
				call.ID,
			)
		}

		seen[call.ID] = struct{}{}
	}

	return nil
}

// executeOne 执行单个工具。
// 工具级错误通过 ToolResult 返回，不中断整个批次。
func (e *Executor) executeOne(
	ctx context.Context,
	task executionTask,
) (result schema.ToolResult) {
	result = schema.ToolResult{
		CallID: task.call.ID,
		Name:   task.call.Name,
	}

	started := false

	// 隔离工具执行期间发生的 Panic。
	defer func() {
		if recovered := recover(); recovered != nil {
			result.IsError = true
			result.Content = ErrToolPanic.Error()
			result.OutcomeUnknown = started && task.mayMutate
		}
	}()

	if err := ctx.Err(); err != nil {
		result.IsError = true
		result.Content = buildToolErrorContent(err)
		return result
	}

	// 即使模型伪造了未暴露的工具名称，也必须拒绝。
	if task.decision == Deny {
		result.IsError = true
		result.Content = ErrPermissionDenied.Error()
		return result
	}

	if task.tool == nil {
		result.IsError = true
		result.Content = ErrToolNotFound.Error()
		return result
	}

	// Approval is inside the run context but outside the tool execution timeout.
	if task.decision == Ask {
		if e.config.Approve == nil {
			result.IsError = true
			result.Content = ErrPermissionDenied.Error()
			return result
		}
		approved, err := e.config.Approve(ctx, task.tool.Info().Clone(), task.call)
		if ctx.Err() != nil || err != nil || !approved {
			result.IsError = true
			result.Content = ErrPermissionDenied.Error()
			return result
		}
	}
	if err := ctx.Err(); err != nil {
		result.IsError = true
		result.Content = buildToolErrorContent(err)
		return result
	}

	// 超时从实际开始执行时计算，不包含排队时间。
	toolCtx, cancel := context.WithTimeout(
		ctx,
		e.config.ToolTimeout,
	)
	defer cancel()

	started = true
	output, err := task.tool.Execute(
		toolCtx,
		task.call.Arguments,
	)

	// 即使 Handler 返回成功，也要检查是否已经超时。
	if ctxErr := toolCtx.Err(); ctxErr != nil {
		result.IsError = true
		result.OutcomeUnknown = task.mayMutate
		result.Content = buildToolErrorContent(ctxErr)
		return result
	}

	if err != nil {
		result.IsError = true
		// ErrInvalidArguments is a pre-execution contract for Tool.Execute.
		// GenericTool wraps handler failures as ErrToolExecution even if
		// the handler itself returns an argument error.
		invalidBeforeExecution := errors.Is(err, ErrInvalidArguments) &&
			!errors.Is(err, ErrToolExecution) && !errors.Is(err, ErrOutputEncode)
		notApplied := errors.Is(err, ErrToolNotApplied) && !errors.Is(err, ErrOutputEncode) && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
		result.OutcomeUnknown = task.mayMutate && !invalidBeforeExecution && !notApplied
		result.Content = buildToolErrorContent(err)
		return result
	}

	result.Content = output

	return result
}

// executeSequential 按照模型生成的顺序串行执行。
func (e *Executor) executeSequential(
	ctx context.Context,
	tasks []executionTask,
) ([]schema.ToolResult, error) {
	results := make([]schema.ToolResult, len(tasks))

	for i, task := range tasks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		results[i] = e.executeOne(ctx, task)
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// executeParallel 使用固定数量 Worker 执行工具。
func (e *Executor) executeParallel(
	ctx context.Context,
	tasks []executionTask,
) ([]schema.ToolResult, error) {
	results := make([]schema.ToolResult, len(tasks))

	workerCount := min(
		e.config.MaxConcurrent,
		len(tasks),
	)

	jobs := make(chan int)

	var wg sync.WaitGroup

	// 启动固定数量的 Worker。
	for range workerCount {

		wg.Go(func() {

			for index := range jobs {
				if ctx.Err() != nil {
					return
				}

				results[index] = e.executeOne(
					ctx,
					tasks[index],
				)
			}
		})
	}

	// 派发任务，Context 取消时停止派发。
dispatch:
	for i := range tasks {
		select {
		case <-ctx.Done():
			break dispatch

		case jobs <- i:
		}
	}

	// 只有生产者负责关闭 jobs。
	close(jobs)

	// 等待所有已启动的工具执行结束。
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return results, nil
}

// buildToolErrorContent 将内部错误转换为可提供给模型的反馈。
func buildToolErrorContent(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "tool execution timed out; " +
			"the operation may already have taken effect"

	case errors.Is(err, context.Canceled):
		return "tool execution canceled"

	case errors.Is(err, ErrInvalidArguments):
		feedback := structured.BuildRepairFeedback(err)

		if feedback != "" {
			return "invalid tool arguments: " + feedback
		}

		return "invalid tool arguments; check the input schema"

	case errors.Is(err, ErrOutputEncode):
		return "tool result could not be encoded; " +
			"the operation may already have taken effect"

	default:
		var public interface {
			ToolFeedback() string
		}

		if errors.As(err, &public) {
			return public.ToolFeedback()
		}

		return "tool execution failed"
	}
}
