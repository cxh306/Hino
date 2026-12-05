# Commit 37 - Graph Executor

## 问题背景

Graph Compile 已经能够校验任务依赖关系，
但尚未提供节点执行及结果传递能力。

复杂 Agent 任务不仅需要确定执行顺序，
还需要管理上游与下游节点之间的数据流转。

## 设计目标

实现基于 CompiledGraph 的通用串行执行引擎，
支持拓扑执行、依赖数据传递及结果管理。

## 实现方案

- 定义 GraphResult。
- 定义 Graph Executor。
- 根据拓扑顺序执行节点。
- 根据直接依赖构建 NodeInput。
- 通过 Runnable.Invoke 调用节点。
- 保存成功节点的输出及完成顺序。
- 支持错误传播、部分结果及 Context 取消。
- 每次 Execute 独立创建执行结果。

## 设计取舍

- 当前采用串行拓扑执行。
- 节点只接收直接上游结果。
- 不共享全局运行时结果 Map。
- NodeInput 中的输出值视为只读数据。
- 当前采用 Fail-Fast 错误处理策略。
- 执行失败时保留已成功节点的部分结果。
- 不修改 CompiledGraph。
- 不重新实现 Middleware。
- 暂不引入并发调度及节点生命周期状态。
- 暂不接入 Agent Runtime。

## 验证方式

通过单元测试验证拓扑执行顺序、
依赖数据传递、多节点结果汇聚、
错误传播、Context 取消及执行状态隔离。

## 业务价值

将 Agent 子任务的执行关系与数据流转显式化，
为后续并发任务调度及上下文隔离提供基础。

## 后续演进

引入 Ready Queue、运行时入度表及并发控制，
实现依赖感知的 Concurrent Scheduler。