# Commit 56 - Session Persistence（会话持久化）

## 问题背景

Commit 55 的 Session 只存在于进程内；退出 chat 后无法延续对话。需要保存已完成的对话，而不是恢复执行中的 Run。

## 核心设计

- `SessionFile` 是本地 JSON 持久化适配器；Session 与 RunState 不增加存储依赖。
- `--session-file` 可选；同一路径重启时自动恢复，缺失文件时创建空会话。未指定仍为临时会话。
- 文件只保存版本及成功轮次的 user/assistant 文本；不保存 System Prompt、工具调用、预算、审批、Artifact Store 或 API Key 配置。
- 每轮成功后先保存再渲染最终结果（流式输出可能已显示）。失败轮次不保存；保存失败则结束 chat 并返回明确错误，避免继续累积未持久化对话。已执行工具副作用不会回滚。
- 通过同目录临时文件、文件 Sync、Close 和 Rename 原子发布快照。旧快照在发布前失败时保持不变。未同步父目录，不能承诺断电后的完全持久性。
- 以独占 `.lock` 目录防止遵循协议的两个进程同时写入同一会话文件。异常退出可能遗留锁；确认没有运行中的写入者后，手动移除空锁目录。不是分布式锁。
- 只接受普通文件、有效 UTF-8、支持的版本以及有界 JSON（4 MiB），损坏文件报错而不覆盖。用户指定的本地目录必须可信，不能把它当作文件沙箱。文件默认权限 0600，已有目录的权限不会被修改。

## 验证

```bash
go test -race ./harness/runtime/ -run SessionFile
go test -race ./internal/cli/ -run 'ChatResume|SessionFileConfig'
go test -race ./...
```

```bash
./bin/hino chat --model qwen3:8b --session-file .hino/sessions/demo.json
# 输入问题，/exit，再执行同一命令继续对话
```

## 设计取舍

不引入数据库、SessionManager、SessionID、自动会话列表、Checkpoint 或分布式锁。每次保存全量快照，适合小型本地 CLI；长期会话超出大小限制时会返回错误，暂不自动裁剪。会话内容可能含敏感数据，明文保存，路径由操作者选择。历史仅是对话上下文，不是当前事实或授权。文件不包含运行中的任务，因此进程中断后只恢复上次成功保存的轮次。

## 学习感悟

会话持久化应保存已提交的对话，而不是复用旧 RunState。通过原子发布和写入互斥，可以降低历史损坏与并发覆盖风险。
