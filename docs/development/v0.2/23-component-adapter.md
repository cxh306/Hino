# Commit 23 - Component Adapter

## 问题背景

V0.1 中的 ChatModel 和 Tool 分别通过 Generate
和 Execute 提供业务能力，无法直接接入 Runnable
统一执行体系。

如果直接修改原有接口，会影响已有组件实现，
并使业务接口与 Framework 的组合能力产生耦合。

## 设计目标

在不修改现有组件接口和执行逻辑的前提下，
将 ChatModel 和 Tool 适配为类型安全的 Runnable。

## 实现方案

- 实现 AdaptChatModel，将 Generate 适配为 Invoke。
- 实现 AdaptTool，将 Execute 适配为 Invoke。
- 复用 RunnableFunc，避免重复定义包装结构体。
- 保持原有输入、输出、Context 和错误传播语义。

## 设计取舍

- Adapter 只负责接口转换，不负责执行行为增强。
- 不在原有组件接口中增加 Invoke 方法。
- Runnable 基础包不依赖具体业务组件。
- 当前仅适配同步执行能力。
- Tool Adapter 不替代 ToolExecutor。
- 暂不修改现有 Agent Runtime。
- Agent Adapter 留到 Agent as Component 阶段实现。

## 验证方式

通过单元测试验证模型与工具适配后的执行结果、
输入参数、错误传播及 Context 透传。

## 后续演进

基于统一执行接口实现 Chain、Parallel、
Middleware、Callback 和 Retry 等通用能力。