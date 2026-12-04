# Commit 33 - Runtime Integration

## 问题背景

V0.2 已实现统一组件执行协议、Middleware、
Callback、Retry、Fallback 和阶段级模型路由。

但通用 Framework 能力尚未完整接入 Agent Runtime。

如果直接包装模型调用，可能导致重试和降级
绕过 RunBudget，同时破坏原有事件及流式执行语义。

## 设计目标

将 Framework 执行治理能力接入 Agent Runtime，
在增强执行可靠性的同时保持预算、生命周期、
事件系统及原有执行语义的一致性。

## 实现方案

- 定义 ModelExecutionConfig。
- 抽取统一的单次模型执行入口。
- 将模型预算检查移动至实际模型调用之前。
- 基于 RunnableFunc 封装模型执行。
- 复用 Callback、Timeout、Retry 和 Fallback。
- 禁止预算耗尽后继续调用模型。
- 为每次模型执行分配独立的 ModelCall 编号。
- 新增 ModelFailed 事件。
- 扩展 CLI 阶段级模型配置。
- 保持原有 Agent Loop 和 ToolExecutor。

## 设计取舍

- Framework 不依赖 Harness。
- 每次实际模型调用独立消耗预算。
- Retry 和 Fallback 仅用于同步模型执行。
- Streaming 暂不支持透明重试与降级。
- StepRecord 保持逻辑执行步骤语义。
- 不重试模型响应校验及工具参数错误。
- 不将整个 Agent Loop 放入 Retry。
- 不强制将现有 Runtime 改造成 Chain 或 Graph。
- CLI 阶段模型继承默认供应商配置。
- 默认关闭新增异常恢复策略。

## 验证方式

通过单元测试验证异常恢复、执行预算、
事件顺序、超时控制及 Streaming 兼容性。

通过 CLI 测试验证阶段级模型配置。

通过原有 Runtime 测试验证向后兼容性，
并使用 Race Detector 检查并发访问安全。

## 后续演进

完成 V0.2 版本验收与发布。

V0.3 将引入 Graph Engine，支持任务依赖分析、
条件分支、并发节点调度及状态隔离。