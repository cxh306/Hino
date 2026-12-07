# Commit 48 - Memory Management

## 问题背景

Context Summarization 只处理当前 Run 的历史膨胀。Run 结束后，新的任务无法复用已经确认的长期经验。直接保存整个 History 又容易把临时观测、失败结果和错误结论带入新任务。

## 设计目标

- 用户显式保存、检索及删除跨 Run 的知识与经验。
- 按当前任务检索相关记忆，限制注入数量和长度。
- 不将记忆视为 System 指令或当前任务的工具证据。
- 复用 Context Manager 和原有模型执行机制，默认关闭。

## 核心设计

在 `harness/memory` 中使用 LocalStore 保存 Note（Key、Content）。用户选择的目录代表记忆命名空间，key 规范化后使用 SHA-256 生成文件名，避免将 key 直接作为路径。每条记忆单独保存为 JSON 文件，使用同目录临时文件和原子 rename 发布更新。相同 key 覆盖旧值。支持 Put、Search、Delete，不依赖模型调用。

Search 使用大小写不敏感的关键词子串匹配，适用于中文和英文明确关键词。优先匹配较长 key，同长度按 key 排序。最多返回 3 条，每条内容最多 512 Runes，key 最多 128 Runes。拒绝非法 UTF-8、非普通文件、符号链接和记录内容与文件名不匹配的情况。

Runtime 在根 Run 启动后按原始用户目标检索一次。DAG 子任务共享只读记忆快照；不同目录相互隔离。同一目录的后续 Run 可以读取新的记忆，已经执行中的 Run 不自动刷新。记忆不写入 History、StepRecord 或 Artifact。

`ContextManager.WithMemory` 为 ReAct、Planning、Task 和 Replan 的请求副本添加历史参考数据；在 System 中只追加固定的安全说明，不加入记忆正文。原始 Goal、工具调用批次及模型参数保持不变。复用 Measure 统计包含工具定义、响应格式的整体输入预算，优先保留原有请求，无法容纳时减少或跳过记忆。不在 Summary、Synthesis 或 Verification 阶段直接注入长期记忆。历史提示不是当前事实，易变信息必须重新验证。

## CLI

```bash
./bin/hino memory put --dir .hino/memory/demo --key server.json '端口配置不等同于实时占用，应执行 query_port 验证'
./bin/hino memory search --dir .hino/memory/demo '分析 server.json'
./bin/hino run --memory-dir .hino/memory/demo --model qwen3:8b '读取 server.json 并检查端口'
./bin/hino memory delete --dir .hino/memory/demo --key server.json
```

`--memory-dir` 默认为空，关闭跨 Run 记忆；显式 memory 命令要求 `--dir`。不要保存凭证、密钥或无权共享的资料。开启记忆后，匹配内容可能作为输入传给配置的模型服务。

## 并发和安全

不同 key 独立发布，POSIX 同目录 rename 保证发布完整记录；相同 key 并发更新以最后成功发布为准。检索时校验文件身份和大小，不返回未验证内容。DAG 子任务只读共享快照，不需要全局锁。不提供模型自动写入工具。

记忆目录由可信配置指定并由用户管理；本地文件权限、校验不等同于安全沙箱或跨租户鉴权。检索与更新并发时没有整个目录的事务快照，单条文件在读取期间被替换可能返回明确错误。未做 fsync，不承诺掉电后持久化。默认 .hino/memory/ 已加入 .gitignore，自定义目录由用户自行保护。

## 测试

- 跨 Store 实例持久化、不同目录隔离、更新、删除。
- 无关记忆过滤、关键词优先级、返回条数和 Unicode 限制。
- 非法路径、文件损坏、符号链接、取消和并发写入。
- 请求预算不足时跳过记忆，原始历史及 ToolCall 协议完整。
- ReAct、Planned、DAG 中的记忆检索及阶段隔离。
- CLI 显式管理与默认关闭。

## 设计取舍与局限

不引入向量数据库、Embedding、LLM 自动提取、自动更新或新的 Runnable。关键词子串匹配不能理解同义词、语义相关性或时效性；检索需扫描目录，适用于小规模本地记忆。模型仍可能错误使用历史信息，提示约束并非绝对保证。记忆并不是 Session 或 Checkpoint，不支持中断恢复。

## 学习感悟

跨 Run 记忆的价值不在于保存更多历史，而在于筛选可复用知识、控制注入范围，并区分历史经验与当前证据。
