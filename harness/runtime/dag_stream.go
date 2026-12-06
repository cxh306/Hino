package runtime

import "context"

func (a *Agent) RunDAGStream(
	ctx context.Context,
	runID string,
	goal string,
) (
	<-chan AgentEvent,
	<-chan StreamResult[DAGRunResult],
) {
	events := make(chan AgentEvent, 16)

	results := make(
		chan StreamResult[DAGRunResult],
		1,
	)

	emitter := newEventEmitter(
		runID,
		events,
	)

	go func() {
		defer close(events)
		defer close(results)

		result, err := a.runDAGWithEmitter(
			ctx,
			runID,
			goal,
			emitter,
		)

		// 先提交最终结果。
		results <- StreamResult[DAGRunResult]{
			Result: result,
			Err:    err,
		}

		event := AgentEvent{
			Type:   EventRunFinished,
			Status: result.Status,
			Usage:  result.Usage,
		}

		if err != nil {
			event.Type = EventRunFailed
			event.Error = err.Error()

			// RunState 初始化失败时可能没有有效状态。
			if event.Status == "" {
				event.Status = RunFailed
			}
		}

		// Context 已取消时，终止事件不保证送达。
		// 最终执行结果通过 results 返回。
		_ = emitter.emit(ctx, event)
	}()

	return events, results
}
