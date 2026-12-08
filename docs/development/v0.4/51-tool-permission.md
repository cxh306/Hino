# Commit 51 - Tool Permission

## 问题背景

模型的 ToolCall 是执行请求，而非授权。仅依赖 System Prompt 或 Skill 的操作规范，无法保证未授权工具不被执行。权限检查需要在确定性的执行边界完成。

## 核心设计

- `PermissionPolicy` 是只读名称白名单，构造时复制名称；精确匹配、默认拒绝未列入名称，不支持通配符。
- nil 策略保持原有无限制行为；非 nil 空白名单拒绝全部工具。
- `Executor.Infos()` 只暴露允许的工具定义，减少无效 ToolCall 和 Token 开销。
- `executeOne()` 在 Handler 执行之前再次检查权限，即使模型伪造工具名称也无法绕过。拒绝以 `ToolResult.IsError` 反馈，保留 CallID 和 Name，其他合法调用可继续执行。
- `RunState` 的 Artifact Executor 继承原 ExecutorConfig；DAG 子任务共享不可变策略。`runToolInfos` 通过对应 Executor 获取可见工具，ToolGate 按可用工具判断并发性。
- 被拒绝的请求仍消耗现有 ToolCall 预算，不允许无限重试。权限拒绝不应被模型解释为重新授权。

## CLI（Commit 51 历史接口）

> Commit 52 已将此 CLI 接口替换为 `--permission-mode readonly|approval|auto`，默认 approval；普通用户无需知道内部工具名称。下面仅保留历史设计记录，当前用法见 [52-human-in-the-loop.md](52-human-in-the-loop.md)。

```bash
./bin/hino run --model qwen3:8b --tool-policy allowlist \
  --allow-tools read_config,read_log "检查服务配置和日志"
```

`--tool-policy unrestricted` 为兼容性默认值；`--tool-policy allowlist` 且不填写 `--allow-tools` 拒绝全部工具。非空 `--allow-tools` 必须显式启用 allowlist。工具名使用 Hino 本地注册名（例如 `mcp_lookup_hint`）。启用 Artifact 和 Skills 不代表授权 `read_artifact` 和 `load_skill`，需显式列入白名单。允许未知的合法名称不会自动注册工具。

## 测试设计

- 白名单精确匹配、非法名称、重复、空策略、并发读取与构造输入隔离。
- 串行及并行批次中拒绝工具的 Handler 不执行，合法工具继续执行，结果保持顺序和 CallID。
- Run 级 Artifact Executor 继承策略；动态注册工具不可绕过策略。
- CLI 解析及模拟模型伪造未暴露工具的完整调用链。

## 设计取舍与局限

本节只实现名称级权限，不实现参数级权限、用户交互审批或操作系统沙箱。Registry 仍负责发现，注册不等于授权；MCP 的连接和发现仍在初始化阶段发生，白名单不阻止这些网络访问。外部工具本身必须可信，防止允许的工具间接访问其他能力。限制只覆盖通过 Executor 的调用，不约束直接调用 Tool.Execute 的应用代码。默认 unrestricted 是为了兼容旧版；生产部署应显式配置最小权限。拒绝文本仍可能受既有 Reduction 限制，完整错误结果保存在 StepRecord（外置规则启用时按现有机制处理）。
