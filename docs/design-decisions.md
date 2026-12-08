# Design Decisions

## V0.2

## ADR-08：泛型 Runnable

### Decision

使用 Runnable[I, O] 作为统一组件执行协议。

### Reason

保持组件输入输出的编译期类型安全，
避免通过 any 和运行时类型断言组织执行流程。

### Trade-off

异构组件的复杂编排需要显式类型转换。

## ADR-09：函数式 Middleware

### Decision

使用函数式 Middleware 包装 Runnable。

### Reason

将超时、观测、重试及降级等横切能力
与组件核心执行逻辑解耦。

### Trade-off

Middleware 的包装顺序会影响执行语义。

## ADR-10：Framework 不依赖 Harness

### Decision

通用 Framework 不引用 Agent Runtime。

### Reason

保持清晰的依赖方向，避免循环依赖，
使 Framework 能够独立复用。

## ADR-11：显式 Provider 注册

### Decision

使用实例级 Provider Registry 和 Model Factory。

### Reason

避免全局状态与隐式 init 注册，
支持独立测试及供应商扩展。

### Trade-off

调用方需要显式初始化模型工厂。

## ADR-12：模型选择与执行分离

### Decision

PhaseModelRouter 只负责返回 ChatModel 实例。

### Reason

保留 StreamingChatModel 等原始模型能力，
避免同步 Runnable 抽象造成能力丢失。

## ADR-13：单次模型执行预算检查

### Decision

将模型预算检查下沉至每次模型执行入口。

### Reason

避免 Retry 和 Fallback 绕过执行预算。

### Trade-off

ModelCalls 与 StepRecord 数量不再保持一一对应。

## ADR-14：禁止透明 Streaming 重试

### Decision

真正进入 Streaming 时禁用 Retry 和 Fallback。

### Reason

已经对外输出的 TextDelta 无法直接撤销，
透明重试可能产生重复内容及执行语义混乱。

### Trade-off

流式请求发生临时异常时可能直接失败。

## ADR-15：区分逻辑步骤与实际调用

### Decision

ModelCall 表示经过预算准入的模型执行。

StepRecord 表示 Agent 的逻辑执行步骤。

### Reason

模型调用可能经历多次重试及降级，
但最终只产生一个有效的逻辑执行结果。

## ADR-16：配置防御性复制

### Decision

构造阶段复制路由 Map 和 Callback Slice。

### Reason

防止外部修改配置影响运行中的组件。

### Trade-off

当前仅复制容器，不复制内部模型实例及闭包状态。
模型和 Callback 自身仍需保证并发安全。

## ADR-17：保留原有 Agent Loop

### Decision

暂不将 ReAct 和 Plan-and-Execute 强制转换为 Chain。

### Reason

Agent Runtime 包含动态工具调用、预算、
生命周期以及复杂的执行控制。

简单 Chain 不适合表达全部运行时行为。

后续通过 Graph Engine 扩展复杂任务编排能力。
## V0.3

## ADR-18：Graph 构建、编译与执行分离

### Decision

Graph Builder 管理结构，CompiledGraph 保存经过校验的拓扑，每次 Run 独立创建调度状态。

### Reason

复用编译结果，避免非法依赖进入执行阶段；Framework 不依赖 Harness。

### Trade-off

只复制拓扑容器，不复制 Runnable 或条件闭包内部状态；Builder 不支持并发修改。

## ADR-19：依赖感知的单写者调度

### Decision

使用 Ready Queue、入边解析计数及有界并发，调度主循环独占 GraphResult 与节点状态。

### Reason

避免层级同步屏障及共享 Map 竞争；终止时取消并等待已启动 Worker 退出。

### Trade-off

独立节点完成顺序不确定；Context 取消依赖组件协作，不能强制终止 Goroutine。

## ADR-20：条件路由与失败传播分离

### Decision

使用 Pending、Active、Inactive、Blocked、Degraded 表达边状态。FailurePolicy 控制全局行为，DependencyType 控制局部失败传播。

### Reason

正常分支跳过与必要依赖失败具有不同语义；弱依赖允许降级但不隐藏错误。

### Trade-off

需要等待全部入边解析；不支持弱条件边或动态修改拓扑。条件判断错误仍全局终止。当前 DAG Agent 只使用普通强依赖和默认 Fail-Fast。

## ADR-21：LLM 规划与确定性执行分离

### Decision

使用 Structured Output 生成 DAGPlan，校验任务引用，再复用 Graph.Compile 检测循环依赖。

### Reason

LLM 负责目标拆解，Harness 负责校验和执行控制。

### Trade-off

合法 DAG 不等同于合理规划；任务数限制为 8，依赖语义及工具可行性仍需验证。暂不让模型生成执行策略。

## ADR-22：独立任务状态与共享 Run 资源

### Decision

每个子任务拥有独立 RunState；共享 BudgetTracker、EventEmitter，并按需要共享 Tool Gate。

### Reason

隔离 History，避免局部任务绕过全局预算；保持事件序号一致，并保护同一 Run 内非并发安全工具。

### Trade-off

组件仍需保证跨 Run 并发安全；事件背压可能影响 Worker；重复 System Prompt 可能增加输入 Token。

## ADR-23：任务结束后统一汇总

### Decision

Worker 保存独立执行快照，Graph 完全退出后合并 Steps 和 Usage，调用计数直接读取共享预算。

### Reason

避免并发写父状态，并保留失败前已记录的执行证据。

### Trade-off

Step Index 按稳定任务顺序汇总，不代表并发时间顺序；缺失的服务端 Usage 无法补算。

## ADR-24：复用 ReAct 与结果验证

### Decision

外层 DAG 调度，内层复用 ReAct Loop，图执行后复用 Synthesis 和 Verification。

### Reason

避免重复建设运行时；保留原有 ReAct 和线性 Planner。

### Trade-off

DAG 暂不自动 Replan。NodeSucceeded 与 RunSucceeded 不等同于任务成功，后续需结合结构化结果和确定性 Evaluation 改进。


## V0.4

## ADR-25：分层管理工具结果和模型上下文

Reduction 仅控制模型可见结果；Offloading 先保存完整结果再以引用替换 History / StepRecord；滚动摘要只压缩旧执行单元。各机制解决不同粒度的问题，默认关闭。模型摘要有成本和信息损失，不能等同于原始证据。

## ADR-26：Run 级 Artifact 资源与只读 Memory 快照

Artifact 属于一次 Run，DAG 子任务共享而不同 Run 隔离；Memory 属于显式目录，跨 Run 使用。通过复制 Registry 创建运行时工具，避免改写全局注册表。选择本地文件存储以减少基础设施依赖；暂不支持分布式一致性、索引或自动清理。

## ADR-27：显式跨 Run 记忆

仅持久化用户确认的内容，采用关键词检索、长度限制和预算检查；请求副本注入且不作为当前证据。暂不引入向量数据库或模型自主写入。

## ADR-28：外部工具适配与渐进式 Skills

MCP 动态 Schema 复用现有 Tool 接口；Skills 通过普通 `load_skill` ToolCall 进入模型上下文。不同能力扩展不要求修改 Agent Loop。当前协议及技能解析都是有界教学子集，不等同于完整标准实现。

## ADR-29：宿主声明能力，用户授权行为

用户选择 readonly / approval / auto，开发者声明 Capability，Executor 在执行前作确定性决策。SDK 名称白名单保持兼容；旧 CLI 名称白名单已移除。未知 MCP 能力不自动批准。同步审批绑定本次调用，缺少授权则拒绝。

## ADR-30：Guardrails 是横切约束，不必独立成模块

保留原有 JSON Schema、文件资源边界、权限、审批、预算和超时。Commit 53 独立 JSON 参数护栏不进入本版本，避免重复解析和职责分散。原始 JSON 检查等未来按真实需求增强现有解析层；未实现能力不计入发布亮点。


## V0.5（课程设计，集成验证待完成）

### ADR-31：Session 与 RunState 生命周期分离

只保留成功的对话轮次，每轮重新创建预算与运行资源。同一会话拒绝并发 Run；本地文件以原子替换和协作锁保护快照。代价是不能恢复未进入最终回答的工具证据，文件锁异常退出后可能需要人工清理。

### ADR-32：检查点以完整 ReAct 轮次为边界

持久化状态与运行时资源分离，恢复原预算计数及证据；执行前写入 in_flight，避免未知副作用被重放。代价是不能自动恢复所有崩溃，也不覆盖 DAG、流式及 Artifact 恢复。

### ADR-33：在已有执行边界记录观测

区分模型尝试、Step、工具批次及墙钟耗时，复用 RunResult，不增加事件总线；DAG 子状态独立汇总。缺失的 Usage 不补造，累计工作时间不等于墙钟时间。

### ADR-34：外部确定性验收

使用合成数据、答案和工具证据评价任务，模型自评不替代验收。严格答案格式有误拒风险，有限测试集不代表真实通用能力。

### ADR-35：不确定副作用停止自动续跑

复用工具能力声明，区分执行前错误与执行后未知状态；不以 ToolCallID 充当业务幂等键。不能回滚副作用或保证 exactly-once。

### ADR-36：成本分析不进入核心 Loop

基于 ModelAttempt 和调用方提供的费率估算；区分未知用量、缺失费率、缓存与推理 Token。仅支持约定的包含式用量语义，逻辑组件不是供应商模型身份，非财务账单。
