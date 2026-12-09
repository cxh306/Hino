# Commit 65 — Workspace EditFile

## 问题与目标

Commit 64 已经有 SearchCode 与 ReadFile。Coding Agent 还需要对现有源码进行最小修改，而不是生成整个文件。要求旧文本精确且唯一，失败时保留原文件，复用现有工具、权限、预算及 ReAct 循环。此节不创建文件、不执行命令、不增加 DAG、Chain 或 Parallel 包装。

## 基准

Commit 64：`166ed577b4730037267706a243797091133cdaa9`，tree `1188957b515869df01c29c645f7421d6f5689bdf`。未增加第三方依赖，保留 go.mod 的 Go 1.27.4。

## 协议与实现

`edit_file(path, old_string, new_string)`：工作区相对路径、旧文本必填且非空、新文本必填（空串表示删除）；原文件与修改后的文件最多 4 MiB，两个片段各最多 64 KiB UTF-8 字节。拒绝 NUL、非法 UTF-8、无变化、零匹配、多匹配（含重叠），保留其余原始字节。结果返回 path、replacements、bytes_before、bytes_after，不重复返回源码。

`replaceUnique` 使用 bytes.Index 查找首次匹配，再从首次位置 +1 检查其他匹配；这能识别 `aaa` 中 `aa` 的重叠匹配。结果容量按替换前后字节差预先计算。

`Workspace.EditFile` 在同一个 Workspace 实例内用 Mutex 串行写入，在锁内重新读取当前文件并校验唯一性。使用现有 `os.Root` 与 `readBoundedRootFile`，拒绝绝对路径、`..`、`.git` 路径组件、静态检查发现的符号链接及特殊文件。父目录以 Root 打开后，同目录用随机名称和 O_EXCL 创建临时文件，写入、设置普通权限位、Sync、Close。提交前检查目标 inode、mode 与当前内容是否改变，并检查 Context，然后 `Root.Rename` 原子替换。Rename 是提交点，成功后不再返回可能让调用方误判未修改的后置错误。失败时尽力删除临时文件。

```mermaid
flowchart TD
    A[读取并检查目标] --> B{旧文本唯一?}
    B -->|否| C[安全错误反馈]
    B -->|是| D[写同目录临时文件]
    D --> E[Sync 并关闭]
    E --> F{目标仍一致?}
    F -->|否| C
    F -->|是| G[Root.Rename 提交]
    G --> H[返回结果并重新读取验证]
```

## 复用现有 Harness

GenericTool 自动生成 Schema；注册 `CapabilityWrite`，`ParallelSafe=false`。readonly 下 Executor 不向模型暴露该工具，且即使伪造调用也拒绝。approval 逐次确认；auto 允许写入。CLI workspace prompt 从只读阶段升级为显式修改、失败重新读取、成功后验证，未授权不重试。SDK 直接调用 Workspace 方法不受 Executor 权限保护，调用者需要自行控制。现有终端审批有 4096 字节参数展示限制，超限时拒绝，避免在看不到完整参数时授权；本节未修改该限制。

## 遗留问题：写失败不一定结果未知

旧 Executor 将写工具 Handler 的所有错误都认为 OutcomeUnknown，Runtime 遇到该标记终止。明确未匹配或匹配歧义时尚未修改目标，不应终止 ReAct。新增可信工具侧 `ErrToolNotApplied` 哨兵；EditFile 仅为明确未提交目标的已知错误包装该哨兵，保留原 ToolFeedback。Executor 通过 errors.Is 识别；超时、取消、panic、输出编码错误及未分类错误仍保守处理。Runtime 代码不需要修改，只扩充回归测试。该标记是受信任工具实现的契约，绝不能由模型声明或用来掩盖未知副作用。

## 测试与验证

实际在 Go 1.23.2 环境运行：

```bash
GOTOOLCHAIN=local GO111MODULE=off go test -race -v \
  components/tool/builtin/edit_text.go \
  components/tool/builtin/filesystem_errors.go \
  components/tool/builtin/edit_text_test.go
```

`TestReplaceUnique` 14 个子测试全部 PASS，Race Detector 通过，实际输出 `ok command-line-arguments 1.033s`。完整 `go test ./...` 实际尝试失败：Go 1.27.4 自动下载时 DNS connection refused，未进入全项目编译。Workspace（原子替换、权限位、路径边界、同实例竞争、临时文件清理）、Executor（权限与错误分类）、Runtime 及 CLI mock 模型修复流程测试已编写，未在匹配工具链下执行。请在本地运行：

```bash
go test ./components/tool/builtin ./components/tool ./harness/runtime ./internal/cli
go test ./...
go test -race ./...
go vet ./...
go build -o bin/hino ./cmd/hino
```

在独立临时工作区体验（approval 会要求确认）：

```bash
workspace=$(mktemp -d)
printf 'package demo\n\nconst Timeout = 30\n' > "$workspace/config.go"
./bin/hino run --provider ollama --model qwen3:8b \
  --workspace "$workspace" --permission-mode approval --timeout 10m \
  '读取 config.go，将 Timeout 从 30 改为 60，重新读取确认。'
cat "$workspace/config.go"
```

## 设计边界

- 不提供跨 Workspace 实例、跨进程或非协作外部写入的强一致性。提交前比对是 best effort，检查和 Rename 之间仍有竞态；也无法识别模型在上一次 ReadFile 后看到的版本是否已过期。后续可增加版本校验、资源锁与隔离 Worktree。
- 同实例 Mutex 是有意的最小实现；等待锁不能主动取消，获取后检查 Context。不同文件写入暂时串行。
- os.Root 不是完整沙箱；根目录及父目录必须可信。符号链接检查不是对抗并发恶意目录替换的保证；不支持完整硬链接、ACL、所有权、扩展属性、特殊权限位保留。Rename 替换的是目录项而非就地修改 inode。只保留普通权限位。
- Sync 文件并 Rename 保证正常支持原子 rename 的本地文件系统下不会暴露半写入目标，但未 fsync 父目录，不承诺断电后的持久化；异常退出或清理失败可能遗留临时文件。
- 不把源码正确性与文本替换成功混为一谈。编译、测试、语义校验留给后续工具及 Evaluation。ReadFile 后再编辑是模型使用规范，不是强制版本协议。
- 本节未处理上一次 Ollama HTTP 500：缺少服务端日志，无法确认根因。

## 知识总结

写工具的关键是精确操作、安全提交、授权和结果语义，而不是新增一套 Agent Runtime。可确定未修改的错误可以进入自我纠错；未知副作用必须阻止盲目重试。

学习感悟：Agent 可靠性来自确定性的操作边界。写入成功不代表任务正确，失败也不代表副作用未知。正确区分错误语义，才能让自主纠错和安全治理兼容。
