# Commit 34 - V0.2 Release

## 版本目标

完成从独立 Agent Runtime 到可组合
Agent Framework & Harness 的架构演进。

## 核心能力

- Runnable 统一执行协议。
- Model、Tool、Agent 组件适配。
- Chain、Parallel、Router。
- Middleware 与 Callback。
- Retry、Fallback 和 Timeout。
- Model Provider 与 Factory。
- Phase-based Model Routing。
- Runtime 模型执行治理。

## 架构成果

建立 Framework 与 Harness 的职责边界。

Framework 提供通用组件执行与编排能力。

Harness 负责执行状态、预算、生命周期、
上下文管理以及 Agent 决策治理。

## 版本验收

- 全量单元测试。
- Race Detector。
- go vet 静态检查。
- 单模型执行验证。
- 多模型执行验证。
- 异常恢复及预算限制验证。
- Streaming 兼容性验证。
- 架构文档更新。
- 版本限制总结。
- 简历项目总结。

## 后续演进

V0.3 将引入 Graph Engine，
解决复杂任务的依赖关系、并发调度、
条件分支及节点状态隔离问题。