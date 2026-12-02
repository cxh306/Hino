# AetherAgent Architecture

## 1. Design Goals

AetherAgent 的核心目标：

1. 屏蔽不同模型 Provider 的协议差异。
2. 将模型推理与工具执行解耦。
3. 控制 Agent 的执行过程与资源消耗。
4. 支持不同 Agent 执行策略。
5. 提供实时事件与执行状态。
6. 为后续组件化、Graph Engine 和 Agent Harness 演进提供基础。

## 2. Architecture Layers

### Application Layer

负责：

- CLI 参数解析
- 配置管理
- 组件依赖组装
- 执行模式选择
- Event 渲染
- 最终结果输出

Application Layer 是业务与框架的边界。

### Model Layer

负责：

- 统一模型输入输出协议
- OpenAI Adapter
- Ollama Adapter
- 非流式模型调用
- 流式模型调用
- SSE 解析与 Delta 聚合

Runtime 依赖 ChatModel 接口，而不是具体 Provider。

### Structured Output

负责：

- Go Type 到 JSON Schema 的转换
- JSON Schema 编译
- Schema 缓存
- JSON 解析
- 输出结构校验

SchemaRegistry 通过 sync.Map 与 sync.Once
避免同一类型的 Schema 被重复生成和编译。

### Tool System

负责：

- 工具定义
- 工具注册与发现
- 工具参数校验
- 工具执行
- 并发控制
- 超时取消
- 错误反馈

GenericTool 将公共执行逻辑与业务 Handler 解耦。

### Context Engineering

负责：

- Token 数量估算
- 输入与输出预算管理
- 历史消息裁剪
- Context Window 约束

当前版本使用估算 Token Counter，
不保证与 Provider 的实际 Tokenizer 完全一致。

### Agent Runtime

负责：

- Agent 执行策略
- Run 生命周期
- 模型调用
- 工具调用
- 执行状态管理
- 全局预算管理
- 执行事件发送

## 3. ReAct Execution

```mermaid
flowchart TD
    Start --> PrepareContext
    PrepareContext --> ModelBudget
    ModelBudget --> Generate
    Generate --> Decision{Finish Reason}

    Decision -->|tool_calls| ToolBudget
    ToolBudget --> ExecuteTools
    ExecuteTools --> AppendHistory
    AppendHistory --> PrepareContext

    Decision -->|stop| Finish
    Decision -->|error| Failed
```

ReAct Runtime 将工具结果反馈给模型，
由模型动态决定下一步操作。

工具参数错误与普通工具执行错误可以作为 ToolResult
反馈给模型，而不必立即终止整个 Run。

## 4. Plan-and-Execute

```mermaid
flowchart TD
    Start --> Planner
    Planner --> ExecutePlan
    ExecutePlan --> Synthesis
    Synthesis --> Verifier

    Verifier -->|Passed| Success
    Verifier -->|Rejected| ReplanBudget

    ReplanBudget -->|Available| Replanner
    Replanner --> ExecutePlan

    ReplanBudget -->|Exceeded| Failed
```

Planner：
将复杂目标拆分为可执行任务。

Executor：
使用 ReAct Loop 执行单个子任务。

Synthesis：
综合子任务报告与工具证据，生成候选答案。

Verifier：
检查候选答案是否满足原始目标以及证据要求。

Replanner：
根据核验反馈生成补充计划。

所有阶段共享全局 RunBudget。

Verifier 的判断仍然具有模型不确定性，
核验通过不代表答案一定正确。

## 5. Streaming Runtime

```mermaid
flowchart TD
    Run --> SharedRuntime
    RunStream --> SharedRuntime
    RunPlanned --> SharedRuntime
    RunPlannedStream --> SharedRuntime

    SharedRuntime --> ExecuteTurn
    ExecuteTurn --> Generate
    ExecuteTurn --> Stream

    Stream --> DeltaAggregator
    Stream --> EventEmitter

    EventEmitter --> EventChannel
    SharedRuntime --> ResultChannel
```

同步和流式执行共享 Runtime。

Event Channel 用于实时通知。
Result Channel 用于返回最终执行结果。

只有 ReAct 和 Task 阶段默认产生 TextDelta。
规划、汇总与核验阶段的内部响应不会直接作为文本流输出。

## 6. Lifecycle Management

Run 生命周期：

- Created
- Running
- Succeeded
- Failed
- Canceled
- BudgetExceeded

RunState 保存执行历史、StepRecord、
TokenUsage 和最终执行状态。

## 7. Concurrency Model

- 单个 Run 由一个 Runtime Goroutine 驱动。
- 独立且允许并发的工具可以受控并发执行。
- Event Channel 使用有界缓冲区。
- Result Channel 容量为 1。
- 消费者提前停止读取事件时必须取消 Context。
- Context 取消后，终止事件不保证送达。

最终 RunResult 是执行状态的权威记录。

## 8. Dependency Principles

- Runtime 不依赖具体模型 Provider。
- Runtime 不依赖具体业务工具。
- Model Adapter 不依赖 Agent Runtime。
- Tool 不负责 Agent 调度。
- Event System 不负责展示。
- CLI 负责所有应用层依赖组装。