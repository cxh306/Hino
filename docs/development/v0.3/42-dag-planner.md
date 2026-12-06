# Commit 42 - DAG Planner

## 问题背景

现有 Plan-and-Execute 采用线性任务规划，
无法显式描述任务之间的依赖关系，
独立任务也无法通过 Graph Scheduler 并发执行。

## 设计目标

通过 LLM 生成结构化 DAGPlan，
将自然语言目标转换为可编译的任务图。

## 实现方案

- 定义 DAGTask 和 DAGPlan。
- 使用 Structured Output 约束规划格式。
- 复用现有模型执行及预算管理机制。
- 校验任务数量、任务 ID 及依赖引用。
- 通过 DAGTaskFactory 构建节点组件。
- 将 DependsOn 转换为 Graph Edge。
- 复用 Graph Compile 完成循环依赖检测。

## 设计取舍

- 保留原有线性 Planner。
- 不扩展通用 Graph Engine。
- 不重复实现拓扑排序算法。
- 不允许 Planner 直接调用工具。
- 默认使用强依赖。
- 不让 LLM 决定执行治理策略。
- 暂不实现 DAG 子任务执行。
- 暂不实现 DAG 动态重规划。

## 验证方式

使用 MockModel 验证结构化任务规划，
使用 Mock Runnable 验证任务图编译及执行。

## 后续演进

将 Graph Node 绑定至 Agent 子任务，
实现独立 History、共享执行预算、
并发事件管理及结果汇总。