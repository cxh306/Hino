# Commit 57 - Checkpoint

## 问题背景

Session Persistence 保存已成功完成的用户对话，但不能恢复尚未完成的 Agent Run。本节针对独立、非流式 ReAct Run，在完整执行轮次之间保存检查点并支持暂停、重启和继续执行。

## 核心设计

- 从现有 `runUntilStop` 提取 `runIteration`，普通 Agent 和 Checkpoint 共享模型执行、摘要、工具执行及 StepRecord 逻辑。
- CheckpointDocument 的版本为 1，记录原始 Goal、RunBudget、HasSummary、RunResult 与阶段。
- RunResult 包含 RunID、History、Steps、Usage、已消费的模型/工具调用次数和时间信息。不会序列化模型客户端、Registry、Executor、Mutex、Callback 或权限对象。
- `ready`：完整轮次已提交，允许从下一次模型决策继续；初始状态也是 ready。
- `in_flight`：下一轮执行前必须先保存这一标记。如果异常退出，不知道工具是否产生过副作用，因此拒绝自动重放。
- `completed`：已成功完成，恢复请求直接返回已保存结果，不重新调用模型或工具。
- `RunPaused` 表示本次调用已按安全边界暂停；持久化的 ready 状态仍属于原逻辑 Run。RunPaused 不属于逻辑 Run 终态。

## 恢复与预算

重新构建 RunState，恢复原 RunID、开始时间、History、Steps、Usage、已消费预算及摘要标记。恢复时要求 RunBudget 和 System Prompt 与检查点一致，验证 History 中完整的 ToolCall/ToolResult 批次、Step 编号及调用计数。新模型、工具、权限及审批函数由当前 Agent 配置初始化，历史授权不被恢复。Memory 重新检索，不保证和旧快照完全相同。调用预算不会重置；CLI timeout 是本次进程调用的时限，Duration 以原 Run 开始时间为基准，包括暂停期间。

## 持久化与安全边界

- 本地受信任目录内使用 JSON 全量快照，限制为 16 MiB，检查文件类型、版本及编码，拒绝符号链接及额外 JSON 文档。
- 通过独占锁目录避免遵守同一协议的进程同时操作同一个文件；崩溃后可能需要人工确认并清除遗留的 `.lock` 空目录。
- 写入同目录临时文件并 Sync、Close、Rename，随后 Sync 父目录。依赖支持这些操作的本地文件系统；Rename 前的失败不覆盖旧文件，Rename 后目录同步失败时不能保证仍为旧文件。in_flight 发布成功之前绝不启动下一轮。
- Checkpoint 为可信的本地明文状态文件，不是防篡改日志，不应加载不可信来源的数据，不应提交包含秘密或日志内容的快照。
- 无法保证 exactly-once，不回滚已发生的工具副作用。崩溃或错误发生在 in_flight 状态时须人工核对外部状态，不能直接改写 phase 以绕过保护。

## CLI 示例

```bash
# 在完成第一个非最终执行轮次后主动暂停（用于演示安全恢复）。
./bin/hino run --model qwen3:8b --permission-mode readonly \
  --checkpoint-file .hino/checkpoints/demo.json --pause-after-turns 1 \
  '读取 server.json 并排查服务启动失败的原因'

# 使用同样的模型、工具根目录和预算配置；无需再次输入原始任务。
./bin/hino run --model qwen3:8b --permission-mode readonly \
  --checkpoint-file .hino/checkpoints/demo.json --resume
```

不设置 `--pause-after-turns` 时正常执行到终止。若模型第一轮直接返回最终答案，则不会暂停，而是保存 completed。新任务不得覆盖已有 checkpoint。普通 run/chat 行为不变。

## 测试

- 文件回读、并发打开拒绝、大小限制、无效文档、符号链接拒绝、旧快照保留。
- 检查点协议完整性、摘要标记、预算/系统提示变化拒绝。
- ReAct 暂停后由新 Agent 恢复，保留预算及证据，已经执行的工具不重放。
- in_flight 错误时拒绝自动恢复、完成状态幂等返回、预算不会因恢复重置。
- CLI 两次进程式启动的模拟模型集成、参数边界。

## 设计取舍与局限

本节仅支持独立非流式 ReAct，不支持 chat、Planned/DAG、Artifact Store 恢复；启用 Artifact Offloading 的 Checkpoint 请求直接拒绝。不实现进程内 goroutine 冻结、正在执行的工具恢复、分布式检查点或外部副作用事务。保存的是完整 RunResult 快照，长任务可能达到文件上限。当前权限模式仍然约束新调用，但无法保证当前工具、模型及外部世界与暂停前完全一致。仅在完整边界的安全恢复是明确支持的能力。

## 学习感悟

Checkpoint 的核心不是序列化所有对象，而是在安全边界记录可恢复状态与执行预算。面对无法确定是否发生过的外部副作用，应拒绝盲目重放。
