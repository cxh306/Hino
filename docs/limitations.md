# Hino (AetherAgent) Limitations

## Current Version

V0.5.0 候选版本（Commit 55–61 课程交付范围；实际集成源码及完整发布验收待确认）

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

- TokenCounter 为近似估算；Rune 长度限制不等于 Token 限制，多模型共享 ContextManager。
- Reduction 会丢失模型可见细节；Offloading 保留完整文件，但工具初次返回仍有瞬时内存开销，Rune 偏移分页需扫描文件。
- Artifact 暂无自动清理、磁盘配额、内容索引或跨机器共享；默认保留 Run 结束后的文件。
- 摘要可能产生信息损失或误判，增加模型调用成本；无可压缩前缀时仍可能触及原始 Context Manager 的预算限制。
- Memory 为显式本地关键词检索，非语义检索；无自动提取、全目录事务、掉电持久性承诺或跨租户鉴权。历史记忆必须重新验证时效性。
- 启用的记忆、技能和工具内容可能传给配置的模型服务，不应存储或暴露凭证。

## Tool Governance

- MCP 仅支持指定版本、loopback IP 的无状态 HTTP JSON 子集；不支持 stdio、SSE、OAuth、动态发现更新或多模态结果等完整能力。
- Skills 仅支持可信本地目录和有限 frontmatter；不执行 scripts、references、assets，也不保证模型自主选择正确 Skill。
- 权限按工具能力或 SDK 名称白名单决策，不能替代参数级授权、真实副作用预览、资源隔离或操作系统沙箱。
- 同步 CLI 审批依赖本地 Unix TTY；缺少批准、取消或错误时拒绝。无持久化审批或中断恢复。
- 权限只保护经过 Executor 的调用；不控制 MCP Bootstrap 网络访问、远端内部行为或直接 Tool.Execute。
- 不包含 Commit 53 独立 Guardrails；现有 JSON Schema 与具体工具资源校验仍有效，但不声称统一原始 JSON 重复字段/大小/深度护栏已实现。
- Prompt Injection 无法仅靠提示或上述机制完全解决；工具输出、记忆及外部描述均可能影响模型。

## Model Execution

- 模型路由采用静态阶段配置。
- 缺少动态模型能力评分。
- 缺少模型级上下文预算配置。
- 已支持单次 DAG Run 内跨子任务共享预算；缺少跨独立 Run 的统一配额。
- 无法精确统计未返回 Usage 的失败请求。
- Streaming 不支持透明重试及降级。
- 无法约束第三方 SDK 内部的隐式 HTTP 重试。

## Runtime（V0.5 集成目标）

- Session 只支持 ReAct 成功对话，文件明文保存，协作锁不提供分布式一致性；历史增长及旧 Artifact 引用未解决。
- Checkpoint 仅支持独立非流式 ReAct 完整轮次边界，不支持任意崩溃恢复、DAG、chat、Artifact Store 或审批挂起恢复；in_flight 拒绝自动重放。
- 可观测性为本地 RunResult 记录，不支持完整分布式 Trace、单工具 Handler 耗时、TTFT 或跨 Run 聚合。
- 未知工具结果保护不提供业务幂等、全局事务、已经启动任务的回滚或跨 Run 去重。

## Evaluation（V0.5 集成目标）

- 三个合成配置/日志任务的确定性评分，不代表通用 Agent 成功率。严格格式可能拒绝语义正确的回答。
- 真实模型、多模式对照及统计样本仍待补录；不能声称性能提升。
- 成本估算依赖调用方费率和逻辑组件映射，缺失 Usage 无法补算；不是完整账单，也未直接接入 eval 报告。
- 模型自我验证不能完全保证结果正确性。

## Application

- 当前主要支持服务故障诊断场景。
- 缺少完整 Coding Agent 工具集。
- 缺少文件编辑及代码搜索能力。
- 缺少受控命令执行。
- 缺少代码修改后的自动验证流程。

Target: V1.0
## Release Acceptance

V0.4 上传基准为 `cbee41c75e0228ddb09b5415580dce34d05f3ce3`。本次仅能核对该源码及 Commit 61 Patch，不能读取 Commit 55–60 的实际 Patch 或最新集成源码。因此当前文档是待核对的 V0.5 发布候选，非完整验收证明。Go 1.23.2 无法满足 go.mod 要求的 Go 1.27.4。详见 [V0.5 验收清单](development/v0.5/62-v0.5-release.md)。
