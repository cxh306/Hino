# AetherAgent Limitations

## Current Version

V0.3.0（实现阶段；完整发布验收待确认）

## Graph Execution

- 当前为进程内静态 DAG，不支持持久化调度、动态拓扑修改或循环执行。
- DAG Agent 最多规划 8 个任务，最大并发数固定为 2。
- 模型生成的 DAG 仅经过结构及拓扑校验，不保证依赖语义合理。
- Graph Engine 支持条件边及强弱依赖，但 DAG Planner 暂不生成这些策略。
- DAG Agent 默认使用 Fail-Fast，暂不支持 DAG 自动重规划。
- Context 取消和 Panic Recovery 无法强制终止永久阻塞或不协作的节点。
- 上游输出内部的可变对象未深拷贝，需遵循只读约定。
- Tool Gate 仅保护同一 DAG Run，跨 Run 共享工具仍需自身保证并发安全。
- 并发模型请求不保证服务端并行推理或端到端加速。
- NodeSucceeded 表示正常返回，不代表子任务实际完成；模型 Verification 可能误判。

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
- 已支持单次 DAG Run 内跨子任务共享预算；缺少跨独立 Run 的统一配额。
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
- 模型自我验证不能完全保证结果正确性；已观察到必要文件读取失败但 Verification 通过的案例。
- 尚无充分的 Linear / DAG 对照数据，不能声明性能提升。
- 缺少模型推理成本的精确核算。

Target: V0.5

## Application

- 当前主要支持服务故障诊断场景。
- 缺少完整 Coding Agent 工具集。
- 缺少文件编辑及代码搜索能力。
- 缺少受控命令执行。
- 缺少代码修改后的自动验证流程。

Target: V1.0
## Release Acceptance

原 ZIP 为 Commit 43 开发快照，工具预算扣减缺陷及事件调用编号归属问题已在课程中给出修复，当前最新仓库是否已合入并通过完整回归仍需确认。

正常真实任务、全量单元测试、Race Detector 和 go vet 结果应在本地验证后补录至 Evaluation。
