# Commit 22 - Runnable 统一执行抽象

## 问题背景

V0.1 中，ChatModel、Tool 和 Agent 拥有各自独立的执行接口。

虽然这些接口能够满足各组件的业务需求，但缺少统一的执行抽象，
导致组件难以直接组合，耗时统计、异常恢复、执行观测等公共能力
也难以统一复用。

## 设计目标

在不修改现有业务接口的前提下，建立统一且类型安全的组件执行协议，
为后续组件编排和执行能力扩展提供基础。

## 实现方案

- 基于 Go 泛型定义 Runnable[I, O] 接口。
- 通过 Invoke 方法统一组件执行形式。
- 实现 RunnableFunc，将普通函数适配为 Runnable。
- 保留原始 Context、执行结果及错误传播语义。

## 设计取舍

- 使用泛型而不是 any，保证编译期类型安全。
- 仅定义 Invoke，不提前引入 Stream、Batch 等能力。
- RunnableFunc 只负责接口适配，不负责执行控制。
- 不修改 V0.1 已有的 ChatModel、Tool 和 Agent。

## 验证方式

通过单元测试验证：

- 正常执行与结果返回。
- 原始错误传播。
- Context 透传。
- 不同输入输出类型的支持。

## 后续演进

基于 Runnable 逐步实现：

- Component Adapter
- Chain
- Parallel
- Middleware
- Callback
- Retry
- Router