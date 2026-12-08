# Commit 50 - Agent Skills

## 问题背景

Tool 与 MCP 提供执行能力，却无法单独描述特定场景的操作方法。将所有业务流程写入系统提示会增加上下文负担。本节通过独立 SKILL.md 和渐进式披露提供可复用的流程知识。

## 核心设计

- 通过 `--skills-dir` 显式启用受信任的本地技能目录，默认关闭。
- 每个直接子目录包含 `SKILL.md`，名称与 frontmatter 的 name 一致。
- 支持一个最小 frontmatter 子集：仅 name、description，两者为单行普通标量或 JSON 双引号字符串。不支持通用 YAML、多行标量及可选元数据；不是完整 Agent Skills 规范实现。
- Bootstrap 建立不可变 Catalog 快照。磁盘内容启动时有界读取，模型初始只看到工具描述中的技能元数据；正文直到 `load_skill` 执行后才进入模型历史。
- `load_skill` 复用 GenericTool、SchemaRegistry、ToolRegistry、ToolExecutor 及现有 Run 预算；不修改 Agent Loop、Runnable 或 Graph。
- 使用 GenericTool 的 JSON 编码长度预检，避免 Reduction / Artifact Offloading 截断或外置技能正文。若限制不足，启动失败，提示调整长度。Context Manager 仍独立检查实际请求预算。
- 目录及文件拒绝符号链接和非法名称；读取有大小限制。目录必须是用户信任的本地配置，不构成 OS 级沙箱。
- Skill 是流程参考，不是实时证据、权限声明或系统级指令。不会自动运行脚本、读取附加资源或联网安装。

## 使用示例

```bash
go build -o bin/hino ./cmd/hino
./bin/hino run --provider ollama --model qwen3:8b --skills-dir examples/skills --max-tool-result-runes 1024 "帮我排查服务启动失败的原因"
```

用户无需知道 Skill 名称，也无需指定 Skill。模型可以根据元数据选择调用 `load_skill`，参数为 `{"name":"service-diagnosis"}`，再使用可用工具完成用户目标。

## 测试

覆盖目录扫描、名称及 frontmatter 校验、大小限制、符号链接、不可变快照、取消、并发读取、未知技能、元数据与正文隔离、JSON 输出预算、CLI 配置，以及模拟模型的发现与调用。

## 已知局限

- 仅支持本地显式安装、最多 16 个技能，每个文件最多 32 KiB、正文最多 6000 Rune、描述最多 256 Rune。
- 本节只保证模型侧渐进式披露；磁盘正文在 Bootstrap 时预读取以形成快照，而不是延迟文件 I/O。
- 不支持完整 YAML、脚本、references、assets、远程安装、动态刷新或权限治理。
- 模型可以忽略 Skill；技能不等于确定性工作流。提示约束不能替代权限检查。
- 多次调用会消耗工具预算并重复写入正文；摘要后可能需要重新加载。技能目录本身也占用工具定义的输入预算。
