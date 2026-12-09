# Commit 64：SearchCode

## 问题与代码基准

Commit 63 已实现 `Workspace.ReadFile`，但模型必须事先知道文件路径。SearchCode 让模型先定位关键词命中的文件和行，再按需读取，不将整个仓库放进上下文。

代码基准为上传的 Commit 62 仓库 `9a28e518803a26426ced766d877a049ff7a9de01` 应用 Commit 63 Patch 后的 Git Tree `9f6946df9e9eb1aa130bf902d05dd0674f7a7805`。应用者信息和时间不同会改变 Commit SHA，但不改变 Git Tree。

## 设计与框架复用

```mermaid
flowchart TD
  A[ReAct model decision] --> B[search_code]
  B --> C[Tool Executor / Permission]
  C --> D[Workspace.SearchCode]
  D --> E[os.Root.FS + bounded file reader]
  E --> F[Matching paths and lines]
  F --> G[Next model decision]
  G --> H[read_file]
  H --> I[Exact source evidence]
```

`search_code` 和 `read_file` 均为 `CapabilityRead`，且 `ParallelSafe=true`。复用 `GenericTool`、SchemaRegistry、Registry、Executor 和既有运行预算。每次搜索是原子工具调用，不额外使用 Chain/Parallel/Router；多个独立工具调用的并发仍由 Executor 管理。搜索结果决定下一步读取路径和行范围，是模型的观察驱动决策，而不是固定业务流水线。

### 为什么不用 ripgrep？

`rg` 是成熟、高性能的搜索工具，适合大型代码仓库。本节为了复用 `os.Root` 文件读取边界，不增加外部可执行程序依赖，选择 Go 标准库 `fs.WalkDir` 和字面量匹配。不承诺与 `rg` 相同的性能、ignore 规则或正则能力。需要外部搜索器时应评估进程隔离、取消、输出预算和访问边界。

## 工具契约

输入：

```json
{"query":"BudgetTracker","max_results":20}
```

`query` 为区分大小写的单行字面量，最多 256 个 Unicode 码点。拒绝空白、CR/LF、NUL 和非法 UTF-8。`max_results` 省略为 20，显式值须为 1–100。Go 方法内部 0 代表省略；JSON Schema 拒绝显式 0。

输出示意（路径和行号仅为说明）：

```json
{"matches":[{"path":"harness/runtime/budget.go","line":12,"preview":"type BudgetTracker struct {","preview_truncated":false}],"scanned_files":3,"skipped_files":0,"skipped_directories":1,"complete":false}
```

- 文件路径为 Workspace 相对路径，行号从 1 开始。
- 每个匹配行只返回一次，即使同一行有多个命中；匹配字面量不解释为正则。CRLF 预览去除行末 CR，ReadFile 保持原始字节。
- 超长行预览截断至 512 UTF-8 字节，尽量保留首次命中位置，且不破坏 UTF-8；非常长的查询不保证完整出现在预览内。预览不是完整源码，也不是修改依据。
- `complete` 为保守标记：仅遍历结束且没有任何跳过项时为 true。常见 Git 仓库因为跳过 `.git` 而为 false，即使没有触及资源限制。空结果不代表代码不存在。
- `stop_reason` 在触及上限时说明停止原因：`match_limit`、`entry_limit`、`file_limit`、`byte_limit` 或 `output_limit`。达到结果上限即停止，因此 `match_limit` 不保证还有更多命中。没有触及上限时该字段省略。
- 预设排除项、读取错误和非文本等都反映在跳过计数中；没有为每个错误返回可能包含宿主机路径的原始错误。根目录打开失败或 context 取消返回错误，不返回可误解为完整的部分结果。

## 资源边界与安全

| 限制 | 默认值 |
|---|---:|
| 匹配行 | 默认 20，最多 100 |
| 单文件 | 512 KiB |
| 全部读取预算 | 32 MiB |
| 访问的目录项 | 10,000 |
| 尝试读取的文件 | 2,000 |
| 单条预览 | 512 UTF-8 字节 |
| 匹配项 JSON 编码 | 60 KiB（不含外层少量元数据） |

`Workspace.SearchCode` 打开一次 `os.OpenRoot`，通过 `root.FS()` 遍历，提取 `readBoundedRootFile` 复用已打开的根目录。读取前后检查普通文件类型和长度，读取时最多读取单文件上限加一个溢出检测字节。失败读取保守扣减整次允许读取量（包含溢出检测字节），避免大量失败文件绕过总预算；若剩余预算不足一次最大读取额度，则停止。

默认跳过隐藏路径（包括 `.git`、`.env`）、`vendor`、`node_modules`、符号链接、特殊文件、无效 UTF-8、NUL 文本、超限或不可读文件。隐藏路径过滤仅用于搜索，不改变 Commit 63 ReadFile 的访问范围，也不是通用秘密检测。允许根内普通文本文件包含敏感信息；不应将这些过滤规则当成权限机制。

当前实现面向 macOS/Linux 的可信项目根目录。`fs.WalkDir` 为按字典序遍历会读取每个目录的全部目录项并排序，10,000 项限制是遍历回调限制，不是单目录内存硬上限。取消在回调、文件读取前后及行循环检查，不能中断所有阻塞的文件系统调用。与前一节一致，不承诺抵御恶意并发根目录替换、硬链接、挂载或文件修改竞态；没有文件系统快照语义。搜索不执行 shell、不执行外部命令。后续可根据真实大型仓库测量决定是否改为分批目录遍历或隔离的搜索进程。

## 核心代码位置

- `components/tool/builtin/search_scan.go`：输入校验、遍历、资源限制及匹配预览。
- `components/tool/builtin/search_code.go`：Workspace 根目录与 GenericTool 注册适配。
- `components/tool/builtin/filesystem.go`：提取共享 `readBoundedRootFile`，保持现有 `readBoundedFile` 调用接口。
- `internal/cli/bootstrap.go`：Workspace 模式注册两个只读工具，调整 System Prompt。
- `internal/cli/workspace_test.go`：模拟模型三次调用，检验 search_code → read_file → 最终回答；检查工具调用 ID 以免旧搜索预览冒充读取结果。

## 测试与实际验证状态

当前环境安装 Go 1.23.2，而仓库 `go.mod` 要求 Go 1.27.4。执行 `go test ./...` 时自动下载工具链因 DNS 连接失败，未进入编译，因此 Workspace/Executor/CLI 集成测试及全量回归均待匹配工具链验证。未修改 go.mod，也未伪造测试结果。

实际已运行的独立核心测试（无需第三方依赖及 `os.Root`）：

```sh
GOTOOLCHAIN=local GO111MODULE=off go test -v \
  components/tool/builtin/search_scan.go \
  components/tool/builtin/filesystem_errors.go \
  components/tool/builtin/search_scan_test.go
```

6 个顶层测试全部通过（其中 4 个限制子测试通过）。同一命令增加 `-race` 后也全部通过（1.026s），仅覆盖独立搜索核心。覆盖字面量、大小写、CRLF、UTF-8、多匹配、无匹配、排除路径、扫描上限、JSON 编码上限、长行预览和取消。真实 Workspace 根目录隔离及工具集成测试已经编写，但在当前环境尚不能执行。

本地执行：

```sh
go test ./components/tool/builtin ./internal/cli
go test ./...
go test -race ./...
go vet ./...
go build -o bin/hino ./cmd/hino
./bin/hino run --provider ollama --model qwen3:8b --workspace . \
  --permission-mode readonly '搜索 BudgetTracker，读取相关代码，解释预算是如何限制模型调用次数的。'
```

## 知识总结

SearchCode 将文件定位与精确源码读取分离，使用有限、可解释的结构化搜索结果支撑模型的下一步决策。复用 Workspace 与工具执行治理，可以在不改变 Agent Loop 的情况下扩展编码能力。限制扫描范围、读取量和结果规模，同时显式反馈不完整性，是可靠检索工具的关键。
