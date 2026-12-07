# Commit 46 - Artifact Offloading

## 问题背景

Tool Result Reduction 虽然能够控制工具结果进入模型上下文时的大小，但仍然存在两个问题：

- 完整工具结果仍然保存在 StepRecord 中，持续占用运行时内存。
- 被截断的内容无法被模型主动重新获取，可能导致关键证据丢失。

因此，需要将大体积工具结果外置存储，并通过轻量引用和按需读取机制，实现上下文与原始数据的分离。

## 设计目标

- 将超过长度限制的工具结果保存至本地文件。
- 使用 ArtifactID 和预览内容替代完整工具结果。
- 提供 read_artifact 工具，支持模型按需分页读取。
- 保证原始执行证据不丢失。
- 支持 DAG 子任务共享 Artifact Store。
- 保证不同 Agent Run 之间的资源隔离。
- 兼容原有 Tool Result Reduction。

## 核心设计

### 1. Artifact Store

在 harness/artifact 模块中定义统一存储接口：

- Save：保存完整工具结果，返回 Artifact 引用。
- Read：根据 ArtifactID、Offset 和 Limit 分页读取内容。

当前采用 LocalStore 实现，通过本地文件保存原始数据。

每次 Run 创建独立的存储目录，并使用 os.CreateTemp 生成 Artifact 文件，避免并发写入时发生文件名冲突。

分页读取采用 Unicode Rune 作为偏移单位，通过 bufio.Reader 逐步读取内容，避免破坏 UTF-8 字符，也不需要将完整文件重新加载至内存。

### 2. Artifact Offloading

在 Context Manager 中实现工具结果外置处理。

当 ToolResult.Content 超过 MaxToolResultRunes 时：

1. 将完整内容保存至 Artifact Store。
2. 生成 ArtifactID 和原始长度信息。
3. 复用 Reduction 生成 Head + Tail 预览。
4. 使用 Artifact 引用及预览替换原始 Content。
5. 将轻量结果写入 History 和 StepRecord。

Artifact 元数据、提示信息及预览内容均计入长度限制。

只有完整内容保存成功后，才允许替换原始工具结果。如果存储失败，则保留尚未成功外置的原始证据，并返回明确错误。

### 3. ReadArtifactTool

在 components/tool/builtin 中实现 read_artifact 工具，复用现有 GenericTool 和 JSON Schema 校验机制。

工具输入参数：

- artifact_id：需要读取的 Artifact 标识。
- offset：从零开始的 Rune 偏移量。
- limit：本次请求读取的最大 Rune 数量。

工具返回 Content、NextOffset 和 EOF，模型可以根据 NextOffset 继续读取后续内容。

底层存储单次读取上限为 1000 Runes。工具层根据 MaxToolResultRunes 进一步限制实际分页大小，并预留 JSON 序列化空间，避免返回结果被 Reduction 截断。

read_artifact 的成功结果不允许再次触发 Offloading，防止递归外置以及分页协议损坏。

### 4. Run 级资源管理

在 Runtime 中通过 runArtifacts 管理当前 Run 的资源：

- Artifact Store。
- 独立的 Tool Registry。
- 独立的 Tool Executor。

启用 Offloading 时，复制原有 Tool Registry，并在副本中注册 read_artifact，再创建对应的 Tool Executor。

不修改 Agent 原有的全局 Registry，避免不同 Run 之间产生工具注册冲突及存储引用混乱。

RunState 保存当前 Run 的 Artifact 资源，RunResult 记录 ArtifactDir，便于后续问题排查。

### 5. Reduction 与 Offloading 的协作

支持三种工具结果处理模式：

| 模式 | History | StepRecord |
|---|---|---|
| 默认模式 | 原始结果 | 原始结果 |
| Reduction | 压缩结果 | 原始结果 |
| Offloading | 预览与引用 | 预览与引用 |

Offloading 模式下，完整工具结果保存在磁盘中，不再由 StepRecord 长期持有。

Synthesis 和 Verification 同样使用受限的工具证据，不重新加载完整 Artifact，避免原始结果再次造成上下文溢出。

## 并发安全与资源隔离

同一个 Run 的 DAG 子任务共享 runArtifacts，复用父任务的 Artifact Store、Registry 和 Executor。

不同 Run 独立创建存储目录及工具执行资源，避免跨 Run 读取 Artifact。

Artifact Store 使用独立文件保存数据，支持并发写入与读取。

read_artifact 声明为 ParallelSafe，继续复用原有 Tool Executor 和 ToolGate 的并发控制机制。

## 安全设计

- 不直接使用外部 RunID 拼接存储路径。
- 校验 ArtifactID 格式，拒绝非法文件路径。
- 拒绝符号链接及非普通文件。
- 检查打开文件前后的文件身份。
- 限制分页 Offset 和 Limit。
- 使用私有目录及临时文件权限。
- 将工具返回内容视为不可信数据，而不是系统指令。

本地 Artifact 根目录仍然需要由可信配置提供。上述文件访问限制不等同于完整的操作系统级沙箱。

## CLI 配置

新增以下命令行参数：

| 参数 | 默认值 | 说明 |
|---|---|---|
| --max-tool-result-runes | 0 | 单条工具结果最大 Rune 数量 |
| --artifact-root | 空字符串 | Artifact 存储根目录 |

默认关闭 Reduction 和 Offloading，保持原有执行行为。

开启 Offloading 时，MaxToolResultRunes 必须大于或等于 512，以保证 Artifact 元数据及分页协议具有足够的输出空间。

## 测试设计

- Artifact 保存与分页读取。
- Unicode 字符边界处理。
- 非法路径及符号链接校验。
- Artifact 并发保存。
- 不同 Run 之间的资源隔离。
- DAG 子任务共享 Artifact。
- 大型工具结果外置及原始证据恢复。
- 存储失败时保留原始执行证据。
- read_artifact 分页 JSON 完整性。
- ReAct、Plan-and-Execute、DAG 及流式执行集成。
- Synthesis 和 Verification 证据压缩。
- Reduction 向后兼容。

## 设计取舍

- 使用本地文件存储，不引入 S3、MinIO 或数据库。
- 通过 Store 接口保留后续存储实现的扩展能力。
- 复用现有工具注册、参数校验及执行机制。
- 不引入额外的 Runnable、Middleware 或 Artifact Manager。
- 使用 Run 级资源隔离，而不是全局共享存储。
- 暂时保留 Run 结束后的 Artifact 文件，方便问题排查。

## 已知局限

- 工具首次返回完整字符串时，仍然存在瞬时内存占用。
- 基于 Rune 的分页读取需要从文件开头扫描，较大的 Offset 会增加读取开销。
- 暂不支持 Artifact 内容索引及关键词检索。
- 暂不支持 Artifact 自动清理、磁盘配额及跨机器共享。
- Rune 数量限制不等同于 Token 预算。
- 模型可能无法准确判断何时需要重新读取被截断的内容。
- 单条工具结果受限并不意味着整个 History 不会持续膨胀。

## 后续演进

通过 Context Summarization 对较早的完整执行轮次进行语义压缩，在保留用户目标、任务进度和 Artifact 引用的同时，控制长任务执行过程中不断增长的上下文。

## 学习感悟

Artifact Offloading 将原始数据与模型上下文分离，通过外置存储、轻量引用和按需读取，在保证执行证据完整性的同时降低上下文与长期内存开销。