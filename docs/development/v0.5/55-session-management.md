# Commit 55 - Session Management（会话管理）

## 问题背景

原有 Agent.Run 每次创建独立 RunState，下一次用户提问无法引用上一轮对话。Session 需要跨 Run 维护用户消息和最终回答，而不是重复使用已经结束的 RunState。

## 核心设计

- Session 是进程内的对话对象，零值可用。只记录成功 Run 的 User/Assistant 消息对，不保存 System Prompt、ToolCall、ToolResult、Steps、Usage 或旧 Artifact Store。
- Agent.RunInSession 和 RunInSessionStream 读取已提交历史，再通过原有 ReAct 执行循环创建全新的 RunState。原 Run/RunStream 及 Planned/DAG 接口保持兼容。
- 每次 Run 独立获取预算、事件序号、权限审批、记忆检索结果和 Artifact Store。历史回答只提供对话线索，不等于当前证据或授权；实时事实仍需验证。
- 只有 RunSucceeded 且没有执行错误时才原子追加用户消息和最终回答。失败、取消、预算耗尽不污染已提交历史；这不代表已发生的工具副作用会被回滚。
- 同一个 Session 只允许一个活动 Run。Mutex 保护短时间的快照/提交操作，不持锁执行模型或工具。并行请求同一 Session 返回 ErrSessionBusy；独立 Session 不共享历史。
- Session 不保存摘要或裁剪后的 RunResult.History。现有 Context Manager 与 Summarization 处理当前模型请求；原始成功对话继续保留在 Session 中。

## CLI

```bash
go build -o bin/hino ./cmd/hino
./bin/hino chat --provider ollama --model qwen3:8b --stream
```

在同一进程中逐行输入问题，`/exit` 或 EOF 退出。每轮使用独立的 `--timeout`，模型与工具初始化只执行一次。失败轮次报告错误后允许继续提问。命令仅支持 ReAct，原 `hino run` 行为不变。审批仍通过现有控制终端交互，管道输入不能替代审批。

## 测试

验证对话连续性、失败与取消不提交、不同 Session 以及普通 Run 隔离、预算重置、工具调用协议不跨 Run 泄漏、并发同会话拒绝、流式提交和 CLI 多轮输入。

```bash
go test -race ./harness/runtime/ -run 'Session'
go test -race ./internal/cli/ -run 'Chat'
go test -race ./...
```

## 设计取舍及局限

不引入 SessionManager、数据库、持久化或 Checkpoint。当前只支持进程内 ReAct 会话；进程退出后丢失会话，长会话仍会增加内存占用，旧轮次可能因上下文预算无法提供给模型。摘要不会跨 Run 持久化。旧 Artifact 引用无法通过新 Run 的 read_artifact 恢复。用户同意一次工具调用不构成下一轮授权。CLI 输出故障不等于 Runtime 回滚；已执行操作无法自动撤销。后续再根据需求实现会话持久化及中断恢复。

## 学习感悟

Session 管理对话连续性，RunState 管理单次执行。将两者隔离可以复用历史信息，同时保证预算、证据、权限及执行状态不会跨任务混淆。
