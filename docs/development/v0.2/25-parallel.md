# Commit 25 - Parallel 并发编排

## 问题背景

V0.1 中的 Agent 子任务采用串行执行方式，
无法充分利用相互独立任务之间的并行机会。

虽然 ToolExecutor 已经具备工具并发执行能力，
但 Framework 层缺少通用的组件并发编排机制。

## 设计目标

基于 Runnable 实现类型安全的并发组件组合，
支持结果收集、错误传播和协作式取消。

## 实现方案

- 使用泛型函数 Parallel 组合多个同类型 Runnable。
- 使用 Goroutine 与 WaitGroup 实现并发执行。
- 预分配结果 Slice，保持组件结果顺序。
- 使用 sync.Once 保存第一个执行错误。
- 使用共享子 Context 实现分支取消。
- 等待所有分支退出后返回执行结果。
- 组合结果仍然实现 Runnable，支持与 Chain 组合。

## 设计取舍

- 当前仅支持相同输入输出类型的组件。
- 并发组件共享输入，调用方负责数据竞争控制。
- 任意分支失败时取消其他分支，不返回部分结果。
- 不强制终止不响应 Context 的组件。
- 暂不引入 Worker Pool 和复杂任务调度机制。
- Parallel 不替代已有 ToolExecutor。
- 暂不修改 V0.1 Agent Runtime。

## 验证方式

通过单元测试验证并发执行、结果顺序、错误传播、
Context 取消、重复执行及组件组合能力。

通过 Race Detector 检查并发访问是否存在数据竞争。

## 后续演进

为 Graph Engine 的 Fan-out、Fan-in、
依赖分析和并发节点调度提供基础。