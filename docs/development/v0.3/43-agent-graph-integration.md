# Commit 43 - Agent Graph Integration

## 问题背景

Graph Engine 和 DAG Planner 已经实现，
但尚未与 Agent Runtime 整合。

多个 Agent 子任务并发执行时，
需要解决状态隔离、预算共享、
事件顺序以及执行结果汇总问题。

## 实现方案

- 每个 DAG Task 运行独立 ReAct Loop。
- 子任务独立管理 History 和 Steps。
- 共享线程安全的 BudgetTracker。
- 原子化预算扣减及模型调用编号分配。
- 共享线程安全的 EventEmitter。
- 增加 TaskID 实现事件及执行记录关联。
- 通过 NodeInput 传递上游任务结果。
- 控制跨任务工具批次的并发安全。
- Graph 执行结束后统一汇总结果。
- 复用 Synthesis 和 Verification。

## 设计取舍

- 不修改通用 Graph Engine。
- 保留原有 ReAct 和 Linear Plan 模式。
- 默认使用 Fail-Fast。
- 不共享可变的子任务 History。
- 不重复建设 ReAct Loop。
- 不额外引入 Event Bus。
- 暂不实现 DAG 自动重规划。

## 验证方式

通过 MockModel 和并发单元测试验证
任务调度、预算约束、状态隔离、
事件顺序、用量统计和异常恢复。