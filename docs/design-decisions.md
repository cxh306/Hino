# V0.2 Design Decisions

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