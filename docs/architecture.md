# AetherAgent Architecture

## 1. 架构目标

构建轻量级、类型安全、可组合、可治理的 Go Agent
Framework & Harness。

通过统一协议及确定性工程机制降低 Agent 系统的
开发复杂度，提高执行可靠性与可扩展性。

## 2. 架构分层

```text
Application
    |
    v
Harness
    |
    v
Framework
    |
    v
Components
    |
    v
Schema
```

上述结构为逻辑分层，并不要求所有调用逐层转发。

## 3. Schema

定义统一的数据交换协议：

- Message
- ToolCall
- ToolInfo
- ToolResult
- GenerateRequest
- GenerateResponse
- TokenUsage
- ResponseFormat

Schema 不依赖上层组件及运行时。

## 4. Components

### 4.1 Model

负责模型调用协议抽象与供应商适配。

核心能力：

- ChatModel
- StreamingChatModel
- OpenAI Adapter
- Ollama Adapter
- Provider Registry
- Model Factory

Provider 负责创建模型实例，ChatModel 负责实际推理。

### 4.2 Tool

负责工具定义、注册及执行。

核心能力：

- GenericTool
- Tool Registry
- Tool Executor
- 参数校验
- 并发控制
- 结构化错误反馈
- Context 取消

### 4.3 Structured Output

负责结构化数据生成与校验。

核心能力：

- JSON Schema 自动生成
- Schema 编译缓存
- JSON Schema Validation
- 强类型结果解析

## 5. Framework

Framework 提供独立于 Agent Runtime 的通用执行能力。

### 5.1 Runnable

统一组件执行协议。

```go
type Runnable[I, O any] interface {
    Invoke(ctx context.Context, input I) (O, error)
}
```

Model、Tool 和 Agent 可以通过 Adapter 接入 Runnable。

### 5.2 Composition

支持三种基础组件编排方式：

| Component | Behavior |
|-----------|----------|
| Chain     | 串行执行 |
| Parallel  | 并行执行 |
| Router    | 条件选择 |

### 5.3 Middleware

通过函数式包装扩展组件执行能力。

包括：

- Timing
- Timeout
- Retry
- Fallback
- Callback

Middleware 不依赖具体业务组件及 RunState。

## 6. Harness

Harness 负责管理 Agent 的执行过程。

### 6.1 Agent Runtime

支持 ReAct 和 Plan-and-Execute 两种执行模式。

Runtime 负责：

- 模型执行
- 工具调用
- 消息更新
- 任务规划
- 结果验证
- 有限重规划

### 6.2 RunState

每次 Agent Run 独立创建 RunState。

负责管理：

- RunStatus
- StepRecord
- History
- TokenUsage
- ModelCalls
- ToolCalls

### 6.3 BudgetTracker

负责限制模型调用次数及工具调用次数。

所有阶段共享当前 Run 的执行预算。

Retry 和 Fallback 必须经过相同的预算检查。

### 6.4 ContextManager

负责上下文窗口及输出预算管理。

通过完整对话轮次裁剪历史消息，
避免破坏工具调用与工具响应的关联关系。

### 6.5 PhaseModelRouter

负责根据 ModelPhase 选择 ChatModel。

支持：

- 默认模型
- 阶段级模型覆盖
- 合法阶段校验
- 静态路由配置
- Streaming 能力保留

### 6.6 ModelExecution

负责将 Framework 执行策略接入 Agent Runtime。

```text
PhaseModelRouter
    |
    v
Fallback
    |
    +-- Retry
    |     |
    |     v
    |   Budget Admission
    |     |
    |     v
    |   ModelStarted
    |     |
    |     v
    |   Callback / Timeout
    |     |
    |     v
    |   Primary Model
    |
    +-- Budget Admission
          |
          v
        ModelStarted
          |
          v
        Callback / Timeout
          |
          v
        Backup Model
```

每次模型执行完成后发送 ModelFinished 或 ModelFailed。

每次模型调用均独立消耗预算。

真正进入 Streaming 时不启用透明 Retry 和 Fallback。

### 6.7 AgentEvent

负责对外传递 Agent 执行生命周期信息。

包括：

- run.started
- model.started
- model.finished
- model.failed
- model.text_delta
- tool.batch_started
- tool.batch_finished
- run.finished
- run.failed

## 7. Framework 与 Harness 的边界

Framework 提供通用执行机制。

Harness 决定执行机制的使用条件，并负责运行时治理。

Framework 不依赖 Agent Runtime。

Harness 可以复用 Framework 能力，但不要求所有
Agent 逻辑都必须转换为 Runnable 或 Chain。

## 8. V0.3 演进方向

引入 Graph Engine，支持：

- Node / Edge
- DAG Validation
- Topological Sort
- Dependency-aware Scheduling
- Concurrent Node Execution
- Conditional Branch
- Node State Isolation
- Result Aggregation