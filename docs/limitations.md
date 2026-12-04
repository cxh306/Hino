# AetherAgent Limitations

## Current Version

V0.2.0

## Graph Execution

- 缺少 Graph Engine。
- 缺少 DAG 依赖关系管理。
- 缺少依赖感知的并发节点调度。
- Planner 子任务仍以串行执行为主。
- 缺少节点级上下文及运行状态隔离。

Target: V0.3

## Context Management

- TokenCounter 仍采用近似估算。
- 缺少工具结果压缩。
- 缺少上下文摘要机制。
- 缺少长文本及 Artifact Offloading。
- 多模型共享 ContextManager。
- 缺少长期 Memory 管理。

Target: V0.4

## Tool Governance

- 缺少动态工具作用域。
- 缺少细粒度工具权限治理。
- 缺少 MCP 集成。
- 缺少 Skills 渐进式加载。
- 缺少更加严格的执行证据管理。

Target: V0.4

## Model Execution

- 模型路由采用静态阶段配置。
- 缺少动态模型能力评分。
- 缺少模型级上下文预算配置。
- 缺少跨 Agent 的全局预算。
- 无法精确统计未返回 Usage 的失败请求。
- Streaming 不支持透明重试及降级。
- 无法约束第三方 SDK 内部的隐式 HTTP 重试。

## Runtime

- 缺少 Session 持久化。
- 缺少 Checkpoint Store。
- 缺少中断恢复机制。
- 缺少完整分布式调用链追踪。
- 缺少持久化运行时事件。

Target: V0.5

## Evaluation

- 缺少标准化 Agent Evaluation 数据集。
- 缺少自动任务成功率统计。
- 缺少多模型策略效果评估。
- 模型自我验证不能完全保证结果正确性。
- 缺少模型推理成本的精确核算。

Target: V0.5

## Application

- 当前主要支持服务故障诊断场景。
- 缺少完整 Coding Agent 工具集。
- 缺少文件编辑及代码搜索能力。
- 缺少受控命令执行。
- 缺少代码修改后的自动验证流程。

Target: V1.0