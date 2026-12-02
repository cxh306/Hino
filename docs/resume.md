# 项目经历

## AetherAgent — Go Agent Framework & Harness

项目介绍：

基于 Go 自主设计并实现的 Agent Framework 与 Harness，
支持多模型协议适配、工具调用、结构化输出、任务规划、
流式执行、上下文管理与结果核验，并通过服务诊断场景
验证完整 Agent 执行链路。

技术栈：

Go、Generics、Reflection、JSON Schema、SSE、
OpenAI API、Ollama、Context、Goroutine、Channel。

## 核心工作

- 自主设计统一 ChatModel 抽象及 OpenAI、Ollama
  协议适配层，实现 Tool Calling、Structured Output
  与 SSE Streaming，通过 Delta Aggregator 完成
  增量文本及工具参数聚合。

- 基于 Go Generics 构建通用工具框架，设计
  SchemaRegistry、ToolRegistry 和 ToolExecutor，
  利用 sync.Map 与 sync.Once 缓存 Schema，
  支持参数校验、受控并发、超时控制及异常恢复。

- 构建统一 Agent Runtime，实现 ReAct 和
  Plan-and-Execute 双执行模式，支持任务规划、
  子任务执行、证据汇总、结果核验与有限次数重新规划，
  通过全局 RunBudget 控制模型及工具调用次数。

- 实现 Token Estimation、Context Budget、
  历史消息裁剪及 Agent Event System，利用有界 Channel、
  背压机制和 Context 取消实现流式执行及生命周期管理。

- 针对真实模型运行中的冗余规划、重复工具调用及
  上下文膨胀进行优化。在 Qwen3:8B 服务诊断场景的
  探索性实验中，累计 Token 消耗由 24547 降至 11202，
  端到端执行耗时由 144.56s 降至 76.92s。

## 项目状态

V0.1: Mini Agent

后续演进方向：

- Agent Framework
- Graph Engine
- Agent Harness
- Production Runtime
- Coding Agent