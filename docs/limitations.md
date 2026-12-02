# Known Limitations

本文记录 V0.1 的已知问题以及后续架构演进方向。

## L01 - Single Model Architecture

Current:
Planner、Executor、Synthesis、Verifier 共用同一个模型。

Problem:
无法针对不同阶段平衡推理质量、成本与延迟。

Solution:
Model Routing / Phase-specific Model Selection

Target: V0.2

## L02 - Runtime Coupling

Current:
Agent Runtime 内部直接组织各个执行阶段。

Problem:
组件难以独立组合、扩展和复用。

Solution:
Runnable / Middleware / Component Composition

Target: V0.2

## L03 - Insufficient Execution Tracing

Current:
CLI 主要展示执行事件和最终统计。

Problem:
不方便定位具体模型请求、工具结果和阶段耗时。

Solution:
Callback / Tracing / Observability

Target: V0.2 - V0.5

## L04 - Sequential Task Execution

Current:
Planning Agent 按顺序执行所有子任务。

Problem:
无法利用独立任务之间的并行机会。

Solution:
Graph Engine / DAG Scheduler

Target: V0.3

## L05 - Shared Task Context

Current:
所有子任务共享全局执行历史。

Problem:
任务之间相互干扰，输入上下文不断膨胀。

Solution:
Context Isolation / Graph State

Target: V0.3

## L06 - Redundant Context

Current:
History 与 Completed Reports 重复包含任务信息。

Problem:
产生额外输入 Token 消耗。

Solution:
Context Engineering / Reduction / Summarization

Target: V0.4

## L07 - Redundant Planning

Current:
Planner 可能生成重复或不必要的子任务。

Problem:
增加模型调用次数和执行延迟。

Solution:
Dynamic Planning / Task State / Evidence Reuse

Target: V0.4

## L08 - Tool Scope

Current:
子任务默认可以访问所有已注册工具。

Problem:
模型可能超出当前子任务的执行范围。

Solution:
Tool Scope / Permission

Target: V0.4

## L09 - Verification Reliability

Current:
主要使用 LLM 判断最终答案是否正确。

Problem:
Verifier 可能错误接受事实不准确的答案。

Solution:
Deterministic Verification / Evidence Validation

Target: V0.4

## L10 - Limited Tool Security

Current:
工具主要依赖参数校验、目录限制与超时控制。

Problem:
未来接入文件修改和命令执行时，需要更完整的安全机制。

Solution:
Sandbox / Permission / Approval

Target: V0.4

## L11 - No Persistent Session

Current:
RunState 仅保存在内存中。

Problem:
进程退出后无法继续历史会话。

Solution:
Session Store / History Persistence

Target: V0.5

## L12 - No Checkpoint

Current:
任务中断后需要重新执行。

Problem:
复杂长任务无法从中间状态恢复。

Solution:
Checkpoint / Resume / Idempotency

Target: V0.5

## L13 - Limited Evaluation

Current:
主要依赖单元测试和人工观察真实模型执行结果。

Problem:
无法持续量化任务成功率及答案质量。

Solution:
Agent Evaluation / Dataset / Deterministic Assertions

Target: V0.5

## L14 - Approximate Token Counting

Current:
通过启发式方法估算输入 Token。

Problem:
估算结果可能与实际模型 Tokenizer 存在偏差。

Solution:
Provider-aware Token Counter

Target: V0.4

## L15 - Limited Application Scope

Current:
主要应用场景为服务诊断。

Problem:
尚不具备完整 Coding Agent 能力。

Solution:
Code Search / File Editing / Command Execution /
Test Execution / Agent Skills

Target: V1.0