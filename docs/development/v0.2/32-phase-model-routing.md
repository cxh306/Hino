# Commit 32 - Phase-based Model Routing

## 问题背景

V0.1 中所有 Agent 执行阶段共享同一个 ChatModel。

不同阶段对复杂推理、工具调用、信息整合及结果验证
存在不同的模型能力需求。

单模型执行限制了模型选择的灵活性，
无法针对不同执行阶段优化推理成本及任务质量。

## 设计目标

实现基于 ModelPhase 的模型选择机制，
在保留现有 Runtime 执行语义的前提下支持多模型协同。

## 实现方案

- 实现 PhaseModelRouter。
- 支持默认模型与阶段级模型覆盖。
- 校验模型配置及合法执行阶段。
- 构造时复制模型路由表。
- 在 AgentConfig 中增加 PhaseModels。
- 在 generate 方法中根据 Phase 选择模型。
- 保留选中模型的 Streaming 能力。
- 兼容原有 NewAgent 接口及单模型执行模式。

## 设计取舍

- 模型路由只负责选择，不负责执行。
- 不强制复用同步 Runnable Router。
- 不修改 GenerateRequest 数据协议。
- 模型实例在初始化阶段创建并复用。
- 所有模型共享当前 Run 的执行预算。
- 暂时共享 ContextManager。
- 不引入动态模型评分及负载均衡。
- 暂不接入 Retry、Fallback 和 CLI 多模型配置。

## 验证方式

通过单元测试验证默认路由、阶段覆盖、
非法配置、路由表隔离和多模型执行。

验证原有预算、TokenUsage、AgentEvent
及 Streaming 能力保持正确。

## 后续演进

在 Runtime Integration 阶段整合模型路由、
Middleware、Callback、Retry 和 CLI 配置。

后续通过 Agent Evaluation 验证模型分配策略
对任务成功率、执行耗时和推理成本的影响。