# Hino (AetherAgent) Architecture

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

### 4.3 MCP

`components/mcp` 负责本地 HTTP JSON-RPC 握手、发现及调用；`components/tool/mcp.go` 将外部动态 Schema 和结果适配成现有 Tool 接口。工具发现属于 Bootstrap，不需要修改 Agent Loop。只支持固定版本 2025-11-25 的无状态 HTTP JSON 子集；不信任远端自我声明的能力或并发属性。

### 4.4 Structured Output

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

## 8. V0.4 Advanced Harness

### 8.1 Context Engineering

```text
Tool Executor -> ToolResult
    |-- disabled: original -> History / StepRecord
    |-- reduction: bounded preview -> History; original -> StepRecord
    `-- offloading: original -> local Artifact Store
                     preview + ID -> History / StepRecord
                           ^
                           | read_artifact (paged, same Run)

Before each ReAct-loop model request:
    optional rolling summary -> request-only memory -> Context Prepare -> LLM
```

Reduction 使用 Rune 级首尾截断；Offloading 先持久化再替换结果，失败不丢弃尚未外置的原始证据。Synthesis / Verification 使用受限证据而不是自动读取整个文件。`read_artifact` 通过 GenericTool 分页返回完整 JSON，按实际结果长度约束分页。

摘要按输入 Token 预算比例触发，保护原始目标、最新用户目标和完整 Assistant / Tool 批次；成功且缩短上下文时才替换 History。原始 StepRecord 保留，已知 Artifact ID 随滚动摘要保留。摘要模型调用经现有执行边界计费，不递归调用摘要，也不调用工具。只在 ReAct 执行循环尝试摘要，其他独立阶段仍由原有 Context Manager 处理。

### 8.2 Run scope / Memory

每个启用 Offloading 的根 Run 创建独立 Store 和复制后的 Registry / Executor，DAG 子任务共享这组资源。`read_artifact` 只访问当前 Run；不同 Run 的存储目录独立。原全局 Registry 不被运行时改写。

长期 Memory 由用户显式维护，本地目录隔离，按根目标关键词检索至多 3 条，在 Run 内使用只读快照。只在 ReAct、Planning、Task、Replan 的请求副本中注入；不写入 History 或 StepRecord，不直接注入 Summary、Synthesis、Verification。预算不足优先舍弃 Memory。它不是会话历史，也不代表实时证据。

### 8.3 Skills

`harness/skill` 启动时扫描可信本地目录，构建只读 Catalog。模型初始从 `load_skill` 工具描述看到元数据，正文在模型主动调用后进入工具结果。正文预读在本地内存中，并非磁盘懒加载。仅支持有限 frontmatter 子集，不执行脚本或附加资源。Skill 不授予新权限，模型也可能忽略它。

### 8.4 Tool governance

```text
Registry -> Executor.Infos() -> model-visible allowed/ask tools
LLM ToolCall -> Executor -> PermissionPolicy
     Deny -> error ToolResult (no handler)
     Ask  -> ApprovalFunc -> approve exact call or deny
     Allow / approved -> timeout + Tool.Execute -> ToolResult
```

工具能力由开发者声明，未识别能力按 unknown 处理，MCP 默认为 unknown。CLI 默认 `approval`；`readonly` 拒绝非 Read 工具，`auto` 自动允许已分类 Write/Execute，未知能力仍审批。SDK 保留名称白名单用于兼容；工具暴露过滤不是安全边界，实际调用再次授权。Ask 工具保守串行；Run 级 Executor 继承策略。同步审批不支持跨进程恢复。

Guardrails 是现有 JSON Schema、预算、权限、超时及工具自身资源检查等机制的统称。Commit 53 的独立参数护栏方案未纳入本版本；不把重复键、通用字节/深度限制或完整 OS 沙箱描述为已实现。

### 8.5 组件与状态边界

- Agent / RunState：控制执行生命周期、有效历史、步骤记录及共享预算。
- Context Manager：处理模型输入预算、结果压缩和记忆注入；模型摘要执行由 Runtime 负责。
- Tool Executor：授权、审批、批次控制与执行；具体资源校验由工具实现负责。
- Framework：提供可复用编排原语，Chain、Parallel、Router 不要求被当前 Runtime 使用。

## 9. V0.5 演进方向

V0.5 将关注 Session、Checkpoint、运行时持久化、可观测性与 Evaluation。V0.4 没有新增持久化 Session 或完整 Coding Agent 工具集。完整验收仍待本地运行，详见 [Evaluation](evaluation.md) 与 [Limitations](limitations.md)。


## 10. V0.5 Production Runtime

以下模块已在本次上传的集成源码中检查；完整工具链下的回归仍待验证。

- Session 管理成功用户/助手消息对；每轮创建独立 RunState。SessionFile 由 CLI 协调加载及保存，不介入核心循环。
- Checkpoint 保存独立非流式 ReAct 的 RunResult、预算计数与摘要标记。完整轮次为 ready，执行中为 in_flight，成功结束为 completed。恢复重建运行时对象，不重放不确定操作。
- ModelAttempt 与 ToolBatchObservation 在原执行边界采集，RunResult 汇总；DAG 子任务独立采集并由父任务合并。Callback 与 AgentEvent 不被替换。
- Evaluation 在 Runtime 外通过 Runner 获取 RunResult，以固定答案及必要工具证据判分。
- Executor 区分执行前错误与可能产生副作用的未知结果；Runtime 停止盲目续跑。不替代业务幂等、事务或全局取消。
- EstimateCost 从 ModelAttempts 及外部配置费率计算已知成本，不进入模型调用路径，不重置预算。Component 仅为逻辑标识。

```mermaid
flowchart TD
    CLI[CLI / SDK] --> S[Session / SessionFile]
    CLI --> R[Existing Agent Runtime]
    S --> R
    R --> C[Checkpoint at safe boundaries]
    R --> T[Model / Tool execution]
    T --> O[Observations and RunResult]
    O --> E[Deterministic Evaluation]
    O --> P[SDK Cost Estimate]
```

Session、Checkpoint、Evaluation 不必同时启用；上图为能力关系，不是所有 Run 必经的调用链。


## 11. V1.0 Coding Agent 应用层

```mermaid
flowchart TD
    CLI[CLI] --> P[Coding Profile]
    CLI --> S[Coding Service]
    P --> R[Registry / Executor]
    P --> W[Shared Workspace]
    S --> Q[Router: plain / stream]
    Q --> A[Existing ReAct Agent]
    A --> M[Context preparation / Model execution]
    M --> A
    A --> R
    R --> W
    W --> F[Read / Search / Edit / Write / Go test]
    A --> O[RunResult / Steps / Usage]
    O --> E[Evidence report]
    V[Evaluation: independent trials] --> S
    E --> V
```

- `applications/coding/profile.go` 组装 Workspace、工具、提示及权限配置。CLI 仍负责构造通用模型与 Agent；`service.go` 使用 `compose.Router` 路由普通/流式执行，并用 `compose.Then` 组织执行和报告。Execution Envelope 保留部分结果及错误；不复制 Agent Loop、不重置预算。
- `components/tool/builtin`：ReadFile 1-based 闭区间、有界读取；SearchCode 字面量匹配、有界遍历、明确不完整搜索；EditFile 唯一文本替换、临时文件与 Rename；WriteFile 以 Link 原子无覆盖发布；RunCommand 仅固定 Go test 参数、显式启用、受限环境及进程组取消。`os.Root` 约束文件操作，单 Workspace 写锁协调写入和测试，但不能限制任意外部进程。
- `ErrToolNotApplied` 区分已知未提交与未知副作用；测试非零退出是正常观察结果，不等于工具执行异常。权限、预算、Context、事件及工具结果记录仍由现有 Harness 管理。
- Evidence 按 StepRecord 的工具批次提取测试结果，后续写入使此前测试过期。启用 Artifact Offloading 时，模型收到测试输出的预览和引用，StepRecord 保留有大小上限的命令结果供验证。`--require-go-test` 是明确必要条件，不代表任意自然语言任务完成。
- `applications/coding/evaluation` 为 Lookup/Create/Repair 各次试验创建独立临时 Workspace 与 Agent，Chain 组织执行/评分，Parallel 有界批次收集失败及成功结果。严格检查最终 fixture、答案、必要工具序列及 Runtime 结果；Commit 70 独立报告目标、流程、最终 fixture 检查与诊断。不是通用 benchmark 或安全审计。
- `--reasoning-effort none` 仅通过 Ollama provider 显式传递；默认省略字段。不是动态模型路由，也不保证模型服务支持或推理关闭成功。
- 可选 API/SDK 可复用 Coding Service，但 HTTP Server、多租户调度和 OS sandbox 未实现。Coding 证据报告目前只接入 standalone ReAct；通用 Planned / DAG 保留，动态 DAG 并非 Coding 默认路径。

## 12. 发布验证

完整代码基准与验收门槛见 [V1.0 Release](development/v1.0/70-v1.0-release.md)，运行边界见 [Limitations](limitations.md)。
