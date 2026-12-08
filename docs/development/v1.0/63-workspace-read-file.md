# Commit 63 — Workspace & ReadFile

## 1. 问题与代码基准

基准为本次上传 `Hino(3).zip` 的干净 HEAD `9a28e518803a26426ced766d877a049ff7a9de01`（Commit 62）。它已包含 55–61 的实际集成源码。课程 Commit 编号不是 Git 提交数量，53 按课程决定跳过。

通用 Agent 已经具备 Tool Calling、执行治理、上下文预算、权限与错误反馈；但诊断工具 `read_config` / `read_log` 各自面向配置和日志，不能表达任意项目源码的精确行范围。Coding Agent 第一阶段只做只读项目问答：可信调用方配置工作区，模型仅提交相对路径和行范围。

## 2. 设计与复用

```mermaid
flowchart TD
    A[Agent Runtime] --> B[Tool Executor]
    B --> C[GenericTool: read_file]
    C --> D[Workspace]
    D --> E[readBoundedFile: existing helper]
    E --> F[os.Root: local source]
    D --> G[selectFileLines]
    G --> H[ReadFileOutput]
```

- `Workspace` 放在已有 `components/tool/builtin` 中，持有不可变的绝对根路径，不负责调度、模型调用或运行状态。后续工具可复用该对象；目前每次操作打开并关闭根目录，不需要 Agent 增加 Close 生命周期。
- 复用 `validateRoot` / `readBoundedFile`：`filepath.IsLocal`、`os.OpenRoot`、普通文件检查、`O_NONBLOCK`、读取前后大小检查、`io.LimitReader`、UTF-8 与 Context 检查。Workspace 另外拒绝任何 `..` 路径分量和 NUL 内容；不复制文件 I/O 实现。
- `selectFileLines` 是无 I/O 的纯函数。通过 `bytes.IndexByte` 遍历换行符，O(n) 时间；不构造所有行的字符串切片。返回原始字节的选中区间，保留 CRLF、空白行、末尾换行及无末尾换行的文件。
- `NewReadFileTool` 通过 `GenericTool[ReadFileInput, ReadFileOutput]` 自动生成 Schema、校验参数并编码结果；注册元数据为 `CapabilityRead`、`ParallelSafe: true`。现有 Executor 的只读权限、并发、超时、错误结果和 Agent RunBudget 无需改动。
- `builtinError` 原样提取到 `filesystem_errors.go`，以便独立测试纯行范围逻辑；旧诊断工具行为不变。`bootstrap.go` 去掉重复的 `if err != nil`，保留模型初始化错误上下文。
- 单个读取属于原子操作：无需 `Chain` 或 `Router`；多个独立文件的并发由现有 Executor 管理，无需再套一层 `Parallel`。后续 Coding Agent Runtime 再评估组合组件。

## 3. 工具协议

工具名 `read_file`。例如：

```json
{"path":"cmd/hino/main.go","start_line":1,"end_line":3}
```

输入：`path` 必填，相对工作区，Schema 限 1–1024 字符；`start_line` / `end_line` 可选，显式值为正整数。SDK `Workspace.ReadFile` 使用零表示省略。1-based、闭区间；省略 start 从 1 开始，省略 end 最多读 200 行；显式跨度超过 200、反向区间或起始行超过 EOF 返回错误。结束行超过 EOF 时截到实际末尾，但请求跨度仍须合法。空文件从第 1 行读取返回 0–0、total_lines=0；从第 2 行起返回越界。文件最后一个 LF 不产生额外虚假行。

输出示意（假设文件共 3 行）：

```json
{"path":"main.go","start_line":2,"end_line":2,"total_lines":3,"has_more":true,"content":"// comment\n"}
```

`has_more` 表示实际结束行后仍有内容；下一次从 `end_line + 1` 开始。保持内容原样，不在 `content` 中插入行号或归一化换行，方便未来 EditFile 精确匹配。错误不返回部分内容。

文件最大 4 MiB；一次最多 200 行且 content 最多 64 KiB（不是 JSON 编码后的长度，也不是 Token 数）。不静默截断，若片段过长则请求更少行；单行超过上限无法通过本工具读取。读取会检查整个文件大小及 UTF-8；大于 4 MiB 的文件不能通过分页绕过限制。应优先读取短范围并使用既有 ContextManager 控制上下文。

## 4. CLI 接入与安全边界

```bash
go build -o bin/hino ./cmd/hino
./bin/hino run --provider ollama --model qwen3:8b \
  --workspace . --permission-mode readonly \
  '读取 cmd/hino/main.go 的前 30 行并解释入口逻辑'
```

`--workspace` 默认关闭；指定后替换本地诊断工具集合（`query_port`、`read_config`、`read_log`），只注册 `read_file` 并使用源码问答 Prompt。未指定时原诊断 CLI / eval 保持原路径。选择替换而非追加，是为了避免模型通过其他根目录的诊断工具绕过工作区边界。SDK 也可自行创建 Workspace、注册工具并使用现有 Runtime。

本阶段支持普通 run 和无持久化 chat 的工作区选项；禁止同时开启 MCP、Checkpoint 或持久化 Session，避免外部工具引入未定义副作用或恢复时跨工作区混用历史。显式配置的 Skills、Memory 和 Artifact 属于各自原有可信根目录能力，不是 workspace 文件访问；这些能力并未被重新设计或纳入 workspace 的路径安全保证。

安全限制：

- 工作区由可信用户/宿主设置；模型不能在工具参数中指定根路径。默认拒绝绝对路径和任何 `..` 分量，`os.Root` 拒绝逃逸根目录的符号链接；指向根内的相对符号链接允许读取。
- 复用的 I/O 实现面向 macOS/Linux。它防止意外 FIFO 阻塞并拒绝目录/非普通文件。Context 检查不是对任意阻塞 I/O 的硬实时中断保证。
- `os.Root` 不是 OS 级沙箱，不隔离根内挂载、硬链接或敏感文件；当前根路径每次打开，假设可信根路径及其父目录不被外部恶意替换。只选择可信项目，不传入用户 HOME 或系统根目录。若要防御恶意根替换，需要固定根目录句柄及明确生命周期。
- 不自动过滤 `.env`、`.git` 等敏感文件；根内有效 UTF-8 文件可以被读取。不要在含秘密的工作区对外部模型执行不可信请求。文件内容是证据而非指令；Prompt 不是安全边界。
- 读取不是一致性快照，外部并发修改可能让结果陈旧；编辑并发冲突控制留给后续章节。

## 5. 验证

新增测试覆盖纯行范围、工作区访问、工具注册与 readonly 执行、CLI ReAct 工具调用及配置限制。现有 Go 模块及依赖不修改。

本次实际执行环境：Linux amd64 Go 1.23.2；项目 `go.mod` 要求 1.27.4。

```bash
GOTOOLCHAIN=local GO111MODULE=off go test -v \
  components/tool/builtin/file_range.go \
  components/tool/builtin/filesystem_errors.go \
  components/tool/builtin/file_range_test.go
```

实际结果：14 个子用例全部 PASS（`command-line-arguments`，0.002s）。这仅验证真实纯函数源码，不涉及 `os.Root`、第三方 Schema、Executor 或 CLI。

实际尝试 `go test ./...`：Go 1.27.4 自动下载失败（proxy.golang.org DNS 查询 connection refused），退出码 1，未进入项目编译或测试。不能声称全量测试通过。需在匹配工具链、具备依赖的环境执行：

```bash
go test ./components/tool/builtin ./internal/cli
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

## 6. 本节边界与后续

本节不新增 ListDirectory、SearchCode、EditFile、WriteFile 或 RunCommand，也不改 Agent Loop；文件发现交给后续 SearchCode，运行时编排交给 Commit 68，端到端 Coding Agent Evaluation 交给 Commit 69。Commit 70 发布时需进行完整回归，不能以纯函数测试代替集成验收。

## 知识总结

Workspace 是可信的文件访问作用域，而非权限系统或完整沙箱；ReadFile 是该作用域中的只读能力。复用安全 I/O、Tool Executor 与权限策略，按行约束输出，保持源文本原样，就能用很少的新增代码将已有框架用于代码理解任务。

## 学习感悟

Coding Agent 的第一步不是增加模型能力，而是建立可信的工具边界。已有 Harness 负责通用执行治理，Workspace 则负责文件域约束；两者分工明确，才能安全扩展后续编辑和命令执行。
