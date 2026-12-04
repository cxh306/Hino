# Commit 26 - Middleware 执行行为增强

## 问题背景

模型调用、工具执行和组件编排都存在耗时统计、
超时控制及异常处理等公共执行需求。

如果将这些逻辑直接耦合到业务组件中，
会导致重复实现，并降低组件的独立性与可扩展性。

## 设计目标

基于 Runnable 建立统一的 Middleware 机制，
在不修改业务组件的前提下增强其执行行为。

## 实现方案

- 定义泛型 Middleware 函数类型。
- 实现 Wrap，支持多个 Middleware 组合。
- 采用倒序包装，保证洋葱模型执行顺序。
- 实现 Timing Middleware，统计执行耗时。
- 通过 TimingHandler 解耦观测逻辑。
- 实现 Timeout Middleware，控制执行截止时间。
- 增强后的组件仍然实现 Runnable。

## 设计取舍

- 使用装饰器模式和函数闭包，不引入动态代理。
- 通过显式组合选择需要增强的组件。
- Middleware 不依赖具体 Model、Tool 或 Agent。
- Timeout 采用 Context 协作式取消。
- 不强制终止不响应 Context 的组件。
- 暂不处理 Panic Recovery 和 Retry。
- 暂不修改已有 Agent Runtime。

## 验证方式

通过单元测试验证 Middleware 的执行顺序、
错误传播、耗时统计、超时控制及 Context 取消。

## 后续演进

基于 Middleware 实现 Callback、Retry、Fallback
及统一的组件执行治理能力。