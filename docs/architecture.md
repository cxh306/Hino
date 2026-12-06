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

### 5.4 Graph Engine

`framework/graph` 提供独立于 Agent 的通用 DAG 执行机制。

```text
Graph Builder (Node / Edge)
    |
    v
CompiledGraph (Kahn / adjacency / in-degree)
    |
    v
Executor / Concurrent Scheduler
    |
    v
GraphResult (Outputs / NodeStates / ExecutionOrder)
```

- Node 通过 `Runnable[NodeInput, any]` 接入组件；NodeInput 仅包含直接激活依赖的输出。
- Compile 校验非空图及循环依赖，构建邻接表、依赖表和入度表；不执行节点。
- CompiledGraph 不保存 Run 状态，每次执行独立创建状态及路由信息。
- Scheduler 使用 Ready Queue 和最大并发限制，由单写者主循环管理状态；Worker 仅返回执行结果。
- 节点拥有独立子 Context，记录 Pending、Running、Succeeded、Failed、Canceled、Skipped 状态及耗时。
- Conditional Edge 在运行时解析；等待所有入边完成解析，正常跳过继续传播 Inactive。
- FailurePolicy 与 DependencyType 分离：默认 Fail-Fast，Continue 可保留独立分支；强依赖失败阻断，弱依赖失败允许降级，不传递虚假输出。
- Continue 仍汇总节点错误；条件错误、调度错误与父 Context 取消仍终止全图。
- 节点及条件函数支持 Panic Recovery；全局终止后等待已启动 Worker 退出。

编译后的拓扑结构与执行状态分离，但 Runnable、条件闭包及输出内部的可变对象并不自动深拷贝，组件需遵循并发安全及只读约定。

## 6. Harness

Harness 负责管理 Agent 的执行过程。

### 6.1 Agent Runtime

支持 ReAct、线性 Plan-and-Execute 和 DAG 三种执行模式。

Runtime 负责：

- 模型执行
- 工具调用
- 消息更新
- 任务规划
- 结果验证
- 有限重规划（线性 Plan-and-Execute）
- 结构化 DAG 规划及并发子任务执行

### 6.2 RunState

每次 Agent Run 独立创建 RunState。DAG 子任务拥有独立 History、Steps、Usage 和 RunStatus，共享父 Run 的 BudgetTracker 与 EventEmitter。

负责管理：

- RunStatus
- StepRecord
- History
- TokenUsage
- ModelCalls
- ToolCalls

### 6.3 BudgetTracker

负责限制模型调用次数及工具调用次数。

所有阶段和 DAG 子任务共享当前 Run 的执行预算。

通过 Mutex 保护计数及预算准入；AcquireModelCall 将额度扣减与唯一调用编号分配合为一次原子操作。工具批次预算必须依据剩余工具调用额度，而非模型额度。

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

DAG 子任务事件使用 TaskID 标识归属。共享 EventEmitter 对序号分配与 Channel 发送进行串行化，避免并发事件乱序；消费方需持续消费或取消 Context。

### 6.8 DAG Planner

`DAGPlan` 由最多 8 个 `DAGTask` 组成，每个任务包含 ID、Goal 与 DependsOn。

Planner 复用 Structured Output、PhasePlanning 和原有模型执行治理机制，不直接调用工具。先校验任务数量、ID、目标与依赖引用，再通过 DAGTaskFactory 构建 Runnable 节点，由 Graph.Compile 检测循环依赖。

LLM 只生成任务与依赖，不决定并发度、预算、失败策略或条件函数。当前 DAG Agent 使用普通强依赖及默认 Fail-Fast。

### 6.9 DAG Agent Runtime

```text
User Goal
    |
    v
DAG Planner -> Validate -> Graph Compile
    |
    v
Concurrent Scheduler (MaxConcurrent = 2)
    |                      |
    v                      v
Task A ReAct Loop      Task B ReAct Loop
    |                      |
    v                      |
Task C ReAct Loop          |
    |______________________|
    v
Merge task records -> Synthesis -> Verification
    |
    v
DAGRunResult
```

各子任务只接收目标与直接上游结果，不共享可变 History。任务级 RunState 共享全局预算与事件发送器；存在非 ParallelSafe 工具时，使用同一 Run 的 Tool Gate 串行化工具批次。

Graph 执行结束且 Worker 退出后，统一汇总成功、失败和取消子任务已记录的 Usage 与 Steps，保留 TaskID 并重新分配 Step Index；调用计数直接读取共享预算，不重复累加。Synthesis 与 Verification 复用原有逻辑。DAG 模式暂不支持自动 Replan。

NodeSucceeded 表示 Runnable 正常返回，不保证子任务目标达成。工具错误可能被 ReAct 转换为正常文本回答，模型 Verification 也可能误判；需要结合原始工具证据判断任务成功。

### 6.10 CLI

`internal/cli` 负责模式分发、执行配置及输出渲染。DAG 接入使用 RunDAG / RunDAGStream，复用原有最终结果统计，额外展示任务图、节点状态、部分结果和 Verification。并发 TextDelta 按 TaskID 与 ModelCall 缓冲输出，避免不同任务文本交叉。

## 7. Framework 与 Harness 的边界

Framework 提供通用执行机制。

Harness 决定执行机制的使用条件，并负责运行时治理。

Framework 不依赖 Agent Runtime。

Harness 可以复用 Framework 能力，但不要求所有
Agent 逻辑都必须转换为 Runnable 或 Chain。

## 8. V0.4 演进方向

V0.3 已建立 Graph Engine 与 DAG Agent 的实现链路。
后续重点转向 Advanced Harness / Context Engineering：

- Tool Result Reduction
- Artifact Offloading
- Context Summarization
- Memory Management
- MCP 与 Skills
- 工具权限治理

不提前扩展通用 Graph 调度能力；通过实际任务驱动后续设计。
版本验收及已知限制见 [Evaluation](evaluation.md) 与 [Limitations](limitations.md)。
