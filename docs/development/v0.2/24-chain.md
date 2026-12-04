# Commit 24 - Chain 组件编排

## 问题背景

V0.1 中的 Planner、Verifier 和 Synthesis 等执行阶段，
需要手动组织请求构造、模型调用、结果解析及错误处理。

虽然各组件的业务逻辑不同，但它们具有相同的串行执行形式。
缺少通用的组件编排机制，导致执行逻辑难以组合和复用。

## 设计目标

基于 Runnable 实现类型安全的串行组件组合，
使多个独立组件能够组合成新的 Runnable。

## 实现方案

- 使用泛型函数 Then 组合两个 Runnable。
- 将前一个组件的输出作为后一个组件的输入。
- 任意组件执行失败时停止后续执行。
- 复用 RunnableFunc 封装组合后的执行逻辑。
- 组合结果仍然实现 Runnable，支持嵌套组合。

## 设计取舍

- 使用泛型保证组件之间的输入输出类型匹配。
- 使用函数组合而不是基于 any 的动态组件列表。
- 受 Go 泛型方法限制，暂不采用链式 Builder API。
- Chain 只负责编排，不负责执行治理和副作用回滚。
- 不引入反射、动态类型转换和额外状态管理。
- 暂不重构 V0.1 的 Agent Runtime。

## 验证方式

通过单元测试验证：

- 中间结果传递。
- 错误传播和短路执行。
- Context 透传。
- 多组件嵌套组合。
- Chain 重复执行。

## 后续演进

基于 Runnable 和 Chain 进一步实现 Parallel、
Middleware、Callback、Router 及 Graph Engine。