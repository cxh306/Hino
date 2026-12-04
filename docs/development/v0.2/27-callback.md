# Commit 27 - Callback System

## 问题背景

模型、工具及组合组件存在日志记录、耗时统计、
调用次数统计和执行状态观测等公共需求。

如果为每种观测需求单独实现 Middleware，
将产生重复的组件包装及生命周期处理逻辑。

现有 Timing Middleware 仅支持执行结束后的单一 Handler，
无法统一描述完整的组件执行生命周期。

## 设计目标

基于 Runnable 和 Middleware 建立统一的组件回调机制，
实现执行逻辑与观测逻辑解耦。

## 实现方案

- 定义统一的 Event 及生命周期事件类型。
- 支持 Start、Success 和 Error 事件。
- 定义 Callback 函数类型。
- 基于 Middleware 实现 WithCallback。
- 支持多个 Callback 按注册顺序同步消费事件。
- 记录组件名称、事件时间、执行耗时和错误。
- 保持原始组件的执行结果及错误传播语义。

## 设计取舍

- Callback 不依赖具体业务输入输出类型。
- 使用同步回调，保证单次调用内的事件顺序。
- 暂不引入异步事件队列和全局回调注册中心。
- 暂不记录原始输入输出，避免敏感数据泄露。
- 暂不实现 Panic 隔离及完整链路追踪。
- 并发调用时由 Callback 实现保证线程安全。
- 不替代 Harness 层已有的 Agent Event System。

## 验证方式

通过单元测试验证生命周期事件顺序、
多回调分发、执行耗时、错误传播、
Context 透传及组件重复执行。

## 后续演进

结合 Retry、Fallback 和 Runtime Integration，
实现不同执行粒度的统一观测能力。

后续逐步支持调用关联标识、链路追踪、
指标聚合及生产级可观测性。