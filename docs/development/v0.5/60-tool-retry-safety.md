# Commit 60 - 幂等性与安全重试

## 问题

模型调用 Retry/Fallback 和 Checkpoint 已实现。工具 Executor 不自动重试，但错误 ToolResult 会进入 History，模型可能再次请求相同操作。写入或远程调用成功后响应丢失，不能把失败响应等同于操作未执行。

## 最小设计

复用工具注册时的 Capability；仅 Read 被信任为无外部修改，Write、Execute、未知能力均按可能有副作用处理。增加 ToolResult.OutcomeUnknown。只有进入 Tool.Execute 后发生非明确前置校验错误、超时或 panic 才标记。ErrInvalidArguments 表示操作之前拒绝；GenericTool 的 Handler 错误会包装 ErrToolExecution，不能因内部错误恰好包含 ErrInvalidArguments 就视为安全。拒绝审批、权限不足、未找到工具不会标记。成功返回不标记，不代表工具结果能够证明所有外部操作都成功。

Executor 仍执行原有批次并返回有序结果，不新增重试、中间件、缓存、全局状态。Runtime 在现有 executeTurn 记录证据、更新 History 和发出批次结束事件后，检测 OutcomeUnknown 并返回 ErrToolOutcomeUnknown，防止进入下一轮模型决策。普通只读错误、前置参数错误仍由模型纠错。Planned 与 DAG 子任务复用此逻辑；并行任务或同批次其他调用可能已经执行。Checkpoint 保留 in_flight，拒绝自动恢复；验证器拒绝将含未知结果的快照当作安全边界。

## 不是 Exactly-once

ToolCallID 仅用于关联请求与结果，不是业务幂等键；相同参数可以是不同的合法操作。真正的幂等由业务系统使用稳定的 operation ID、唯一约束及原子事务/外部幂等 API 保证。禁止自动续跑不等于回滚，也不能阻止新的 Run 或外层客户端重试。SDK 直接使用 Executor 必须检查 OutcomeUnknown。父 Context 取消可能导致批次结果不返回，现有 Runtime 仍终止；不能据此推断无副作用。工具作者必须准确声明 Capability 与前置参数错误语义。用户需先检查外部状态后再决定是否重试。

## 测试

`go test -race ./components/tool -run ToolOutcomeUnknown`

`go test -race ./harness/runtime -run 'ToolOutcomeUnknown|CheckpointUnknownToolOutcome|CheckpointValidation'`

`go test -race ./...`

## 学习感悟

调用失败不代表业务失败。对于可能改变外部状态的工具，未知结果应停止盲目重试；真正的幂等性需要由业务系统保证。
