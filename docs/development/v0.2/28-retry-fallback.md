# Commit 28 - Retry & Fallback

## 问题背景

模型调用及其他外部组件执行过程中，可能出现网络异常、
服务不可用、限流等临时性错误。

如果所有执行错误都直接终止任务，将降低 Agent 的可靠性。

现有 Framework 已经具备统一执行接口和 Middleware 机制，
因此可以将异常恢复能力从业务组件中抽离。

## 设计目标

基于 Runnable 和 Middleware 实现有限重试与组件降级，
提升组件执行可靠性，并保持恢复策略的可配置性。

## 实现方案

- 定义 RetryConfig，描述最大执行次数、退避时间和错误判定。
- 实现 WithRetry，支持有限次数重试。
- 使用 Timer 和 Context 实现可取消的退避等待。
- 实现 WithFallback，支持切换备用组件。
- 使用 errors.Join 保留主组件和备用组件的失败原因。
- 支持与 Callback、Timeout 等 Middleware 组合。

## 设计取舍

- 默认不重试、不降级，由调用方显式提供错误判定策略。
- 最大执行次数包含首次执行。
- 当前仅实现固定退避和单备用组件。
- 不允许在父 Context 取消后发起新的执行尝试。
- 不引入全局重试状态。
- 不自动重试存在副作用的业务操作。
- 不替代 Agent 的工具纠错和动态重规划机制。
- 暂不接入 Agent Runtime，避免破坏模型执行预算和事件语义。

## 验证方式

通过单元测试验证重试次数、错误判定、Context 取消、
退避等待、组件降级、错误聚合及 Middleware 组合能力。

## 后续演进

结合 Model Provider、Model Router 和 Runtime Integration，
实现模型级异常恢复及可靠性治理。

后续根据实际需求扩展指数退避、Jitter、熔断和限流机制。