# Commit 49 - MCP Protocol

## 问题背景

Hino 已提供 Tool Registry、Tool Executor 和 JSON Schema 校验，但接入每个外部服务需要手动编写本地 Tool。MCP 使工具定义和调用通过标准协议传递。

## 设计目标

- 在启动时连接显式配置的本地 MCP Server，完成版本及能力协商。
- 发现工具并适配为现有 Tool 接口，只注册用户允许的工具。
- 复用原有工具参数校验、预算、错误处理、Reduction、Artifact Offloading 和 DAG ToolGate。
- 不改变 Agent Loop、Graph 或 Runnable 抽象。

## 核心设计

### MCP Client

`components/mcp/client.go` 使用 JSON-RPC 2.0，固定 2025-11-25 协议版本。执行顺序为 initialize、notifications/initialized、tools/list、tools/call。通知不携带请求 ID，正常请求使用原子计数器生成唯一 ID，并验证响应的版本及 ID。

教学实现仅支持无状态 Streamable HTTP 服务的单 JSON 响应，不是完整的 MCP SDK。请求包含协议规定的 Accept 值及初始化后的 MCP-Protocol-Version。SSE 或会话 ID 返回明确的 unsupported 错误。工具发现最多 16 页、256 个定义，拒绝重复名称、循环游标；单响应上限 1 MiB，单次 HTTP 请求超时 30 秒，并尊重 Context 取消。工具调用不做应用层自动重试。

### Tool Adapter

`components/tool/mcp.go` 将发现的动态 inputSchema 转为 `schema.ToolInfo.Parameters`，复用已有 `structured.CompileSchema` 和 `ParseOutput`。支持对象 schema 和本地 JSON Pointer 引用，拒绝可能触发外部 schema 解析的引用及自定义 dialect。模型可见工具名加 `mcp_` 前缀，实际 MCP 调用仍使用服务端原始名称。

`MCPTool.Execute` 校验参数，发送 tools/call，将文本块合并为字符串，成功的 structuredContent 优先使用紧凑 JSON。远端 isError=true 转为本地错误，Tool Executor 生成 IsError ToolResult；JSON-RPC 错误、网络异常和不支持的内容类型也不会伪装为成功结果。

### Runtime 接入

CLI bootstrap 仅在配置 MCP 时进行连接和发现，将允许的工具注册到原有 Registry，初始化失败时拒绝启动。ReAct、Planned、DAG 均复用同一工具执行链路。发现与握手属于启动过程，不占用 Agent 的 ToolCall 预算；模型调用 MCP 工具时按原有规则计费。

MCP Tool 默认 ParallelSafe=false，保守复用批次串行及同一 DAG Run 的 ToolGate，不信任服务端注解推断并发安全，也不保证跨 Run 或跨进程互斥。

## 安全边界

- 默认关闭；显式配置 endpoint 及工具白名单，最多允许 32 个工具。
- 仅连接带显式端口和路径的 loopback IP HTTP URL，不使用环境代理或跟随 HTTP 重定向。
- 不自动注册所有发现的工具；名称冲突或白名单缺失时报错。
- MCP 工具描述、返回内容均为外部数据，不能视为系统指令或当前任务证据之外的授权。
- 白名单不是沙箱，也不是完整审批机制；本节仅使用自己信任的只读服务。取消 HTTP 等待不保证远端操作没有发生。

## CLI 使用

```bash
./bin/hino run --provider ollama --model qwen3:8b \
  --mode react --mcp-endpoint http://127.0.0.1:8765/mcp \
  --mcp-tools lookup_hint \
  "调用 mcp_lookup_hint，查询 server 服务的排查建议"
```

## 测试与验收

- Client：握手、请求/响应 ID、分页（包括空字符串游标）、重复游标、错误结果、Unicode、大整数参数、响应大小、取消和并发 ID。
- Adapter：白名单、动态 Schema、Info 副本、非法参数不发起远端调用、业务错误转换、外部 schema 引用拒绝。
- CLI：在模拟模型和 MCP Server 之间验证工具定义进入模型请求、远端执行结果回传 History，以及模型/工具调用预算统计。
- 当前仅独立 MCP Client 包在 Go 1.23.2 环境通过 Race Detector ×20；Adapter、CLI 及项目回归需在原 Go 1.27.4 环境验证。

## 已知局限

不支持 stdio、SSE 响应、会话、OAuth、跨服务器管理、动态工具列表变更、远端任务协议、多模态内容和 outputSchema 校验；不保证 MCP 工具调用的副作用可撤销。白名单只限制 Hino 对模型暴露的工具，不控制服务端内部权限。本节聚焦协议边界及现有 Tool 接口的复用，后续有实际需要再扩展传输及授权能力。

## 学习感悟

MCP 标准化了外部工具的发现和调用，而 Agent Runtime 仍负责执行治理。通过 Tool 适配层，可以复用现有框架而不修改推理循环。
