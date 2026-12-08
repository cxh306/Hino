# Commit 58 - Observability

## 问题背景

RunResult 已有调用预算、TokenUsage、开始结束时间，StepRecord 已有模型响应与工具证据，Callback 和 AgentEvent 已能观测组件及实时事件。但一个 Step 可能包含多次 Retry/Fallback；模型调用失败时可能没有 Step，非流式执行也没有外部事件消费者。仅通过 Steps 无法准确统计模型尝试失败次数和耗时。

## 核心设计

不新增事件总线、TraceManager 或全局统计器。RunResult 增加 ModelAttempts、ToolBatches，保留既有 Callback、AgentEvent 和 StepRecord。ModelAttempt 包含全局 ModelCall、Phase、TaskID、Component、Duration、Failed 与返回的 Usage；ToolBatchObservation 记录对应模型编号、阶段、任务、请求数、返回数、工具错误数、批次错误与耗时。RunResult.Metrics() 汇总观测记录；CLI 在 stderr 输出汇总，不改变 stdout 的答案协议。

## 执行边界

- invokeModelOnce 在模型调用实际开始时计时，返回后记录。预算扣减成功但开始事件发送失败时，没有实际模型尝试记录。一次失败的调用仍可能返回 Usage，原有统计逻辑不变。
- Duration 包含调用包裹层、Timeout、Callback 和流式文本回调开销，不包含 Retry Backoff 或开始、结束事件传输时间。Failed 是模型调用错误，不等于返回的内容正确或任务成功。
- executeTurn 在 executeToolBatch 前后计时。批次时间包含 ToolGate 等待、审批、调度及执行，不含工具结果 Reduction/Offloading。批次 error 与 ToolResult.IsError 分开统计。批次被取消而 Executor 未返回结果时，无法知道已实际执行多少 Handler。
- DAG 子任务在独立 RunState 中记录，父任务在 Graph 完成后合并。不按计划数组顺序推断实际并发时序；ModelCall 是全局关联编号。
- Clone 同时复制两个观察切片；Checkpoint 复用既有 RunResult JSON 保存与恢复观测。旧版 Checkpoint 不补造历史观测记录。

## 验证目标

- 两次主模型错误后 fallback 成功：3 次观测、2 次失败、1 次 fallback，但只有 1 个 Step。
- 模型完全失败仍有观测；工具错误与 Run 成功可以同时发生。
- DAG 并发时全局调用 ID 唯一，子任务 TaskID 不丢失；Checkpoint 恢复时已保存观测不丢失。
- 快照 Clone 不共享可变切片，旧版无观测数据不会伪造统计。
- CLI 不改变 stdout 输出，stderr 增加汇总。

## 局限与取舍

只记录模型尝试与工具批次的本地结构化观测，不新增模型输入、输出、工具参数和原始错误文本日志。StepRecord 仍保存原有工具证据；错误详情仍来自已有 Callback、Event 和 RunResult。单个工具 Handler 延迟、TTFT、逐次 Retry 次数分类、外部 Trace/Metrics 导出与跨进程聚合暂不实现。DAG 中多个调用可能重叠，工作耗时之和不是墙钟时间；Checkpoint 的 Run 总耗时沿用原始 StartedAt，含暂停间隔。观测失败数不能作为业务任务失败率。

## 学习感悟

可观测性的重点是选择正确的观测边界。一次逻辑 Step 可能对应多个真实模型调用，记录失败尝试与工具批次才能理解 Agent 的真实运行成本。
