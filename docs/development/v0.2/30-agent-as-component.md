# Commit 30 - Agent as Component

## 问题背景

V0.1 中的 Agent 作为独立的 Runtime 执行入口，
无法直接参与 Framework 的通用组件编排。

在复杂任务及 Multi-Agent 场景中，
单个 Agent 可能只负责整个执行流程的一部分。

因此需要将完整 Agent 接入 Runnable 统一执行体系。

## 设计目标

在不修改已有 Agent Runtime 执行逻辑的前提下，
将 Agent 适配为类型安全、可组合的 Runnable。

## 实现方案

- 定义 RunInput，封装 RunID 和 Goal。
- 实现 AdaptAgent，适配 ReAct 执行模式。
- 实现 AdaptPlannedAgent，适配计划执行模式。
- 复用 RunnableFunc 完成接口适配。
- 保留原始 RunResult、PlannedRunResult 和错误。
- 支持与 Chain、Middleware、Callback 等能力组合。

## 设计取舍

- Adapter 位于 Harness 层，避免 Framework 反向依赖。
- 两种执行模式保留独立的输入输出类型定义，
  其中输入统一使用 RunInput。
- RunID 由调用方管理。
- 每次执行仍使用独立的 RunState 和执行预算。
- 暂不实现跨 Agent 的全局预算管理。
- 不自动对整个 Agent 应用重试策略。
- 当前仅适配同步执行能力。
- 不修改现有 Agent Loop。

## 验证方式

通过单元测试验证 Agent 执行、错误传播、
Context 取消、运行状态隔离及组件组合能力。

## 后续演进

为 Multi-Agent、Agent Orchestration 和
Graph Engine 提供统一的 Agent 组件执行协议。