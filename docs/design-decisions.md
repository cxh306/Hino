# Design Decisions

本文记录 AetherAgent V0.1 的核心架构决策及设计取舍。

## ADR-001: Unified Model Interface

Problem:
不同模型 Provider 存在协议差异。

Decision:
定义统一 BaseChatModel 接口，并通过 Adapter
完成协议转换。

Trade-off:
需要维护各 Provider 的兼容性，
但 Runtime 不需要感知协议细节。

## ADR-002: Unified Streaming Interface

Problem:
并非所有模型都支持 Streaming。

Decision:
BaseChatModel 统一提供 Generate 和 Stream，
通过 StreamReader 传递 Message 分片，由 Schema 层完成业务聚合。

Trade-off:
非流式模型可将完整 Message 包装为单分片流，
但不具备真实增量生成能力。

## ADR-003: Generic Tool

Problem:
工具参数解析、校验和结果编码存在重复代码。

Decision:
通过 Go Generics 封装公共执行流程。

Trade-off:
工具输入输出需要满足 JSON 编解码约束。

## ADR-004: Schema Registry

Problem:
重复生成和编译 JSON Schema 会产生额外开销。

Decision:
使用 reflect.Type 作为缓存 Key，
通过 sync.Map 和 sync.Once 管理 Schema。

Trade-off:
缓存生命周期与 Registry 实例绑定，
暂不支持主动淘汰。

## ADR-005: Recoverable Tool Errors

Problem:
工具参数错误不应该直接导致 Agent 失败。

Decision:
将可恢复错误转换为 ToolResult，
由模型根据错误反馈重新决策。

Trade-off:
可能增加模型调用次数，
需要 RunBudget 防止无限重试。

## ADR-006: Global Run Budget

Problem:
Agent Loop 和 Replanning 可能不断调用模型与工具。

Decision:
所有执行阶段共享同一个 BudgetTracker。

Trade-off:
当前主要限制调用次数，
尚未提供精确的累计 Token 或金额预算。

## ADR-007: Turn-based Context Reduction

Problem:
历史消息持续增长可能超过 Context Window。

Decision:
优先按完整用户 Turn 裁剪历史消息，
避免破坏 Assistant ToolCall 与 ToolResult 的关联。

Trade-off:
历史任务中的有效证据可能被移除，
尚未实现摘要与长期 Memory。

## ADR-008: Shared Runtime

Problem:
ReAct、Planning 和 Streaming 存在重复执行逻辑。

Decision:
通过 executeTurn 共享模型调用、
预算管理和工具执行流程。

Trade-off:
随着执行模式增加，Runtime 可能逐渐复杂，
后续需要进一步组件化。

## ADR-009: Verification and Replanning

Problem:
模型生成的答案可能缺乏证据或遗漏目标。

Decision:
引入独立的核验阶段，
核验失败时执行有限次数的 Replanning。

Trade-off:
增加推理成本和执行延迟，
且 LLM Verifier 不能保证事实正确性。

## ADR-010: Event and Result Separation

Problem:
实时执行事件与最终结果具有不同生命周期。

Decision:
分别使用 Event Channel 与 Result Channel。

Trade-off:
调用方需要正确消费事件，
并管理 Context 生命周期。

## ADR-011: Bounded Event Channel

Problem:
无限事件队列可能导致内存持续增长。

Decision:
使用有界 Channel 和背压机制。

Trade-off:
慢消费者可能降低执行速度，
因此必须支持 Context 取消。

## ADR-012: Explicit Execution Mode

Problem:
自动选择执行策略需要额外的模型决策。

Decision:
V0.1 由调用方显式选择 ReAct 或 Planning。

Trade-off:
缺少自动路由能力，
但行为更容易理解、验证和调试。