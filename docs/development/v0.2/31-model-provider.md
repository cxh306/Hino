# Commit 31 - Model Provider & Factory

## 问题背景

V0.1 中模型创建逻辑位于 CLI 内部，
通过 switch 选择不同模型供应商。

随着模型供应商增加及多模型执行需求出现，
模型创建逻辑需要独立于具体应用入口。

## 设计目标

建立统一的模型供应商注册及实例创建机制，
降低模型创建逻辑与应用层之间的耦合。

## 实现方案

- 定义统一的模型创建配置 Config。
- 使用函数类型定义 Provider。
- 实现基于注册表的 Model Factory。
- 使用 RWMutex 保护供应商注册表。
- 支持供应商注册、模型创建及名称查询。
- 封装 OpenAI 和 Ollama 内置 Provider。
- 使用 Factory 替换 CLI 中的模型创建分支。

## 设计取舍

- 使用显式注册，不采用全局注册表或 init 隐式注册。
- Provider 仅负责创建模型，不参与模型执行。
- Factory 不依赖具体模型协议实现。
- 内置供应商注册逻辑集中在 builtin.go。
- 注册表锁不覆盖 Provider 的实际执行过程。
- 不缓存模型实例，不管理模型生命周期。
- 保留原有 ChatModel 和 StreamingChatModel 接口。
- 暂不引入模型路由及动态配置更新。

## 验证方式

通过单元测试验证供应商注册、模型创建、
配置透传、错误传播及并发访问安全。

通过原有 CLI 测试验证模型创建方式变更
不会破坏现有 Agent 执行能力。

## 后续演进

结合 Router 实现 Phase-based Model Routing，
支持不同 Agent 执行阶段使用不同模型实例。