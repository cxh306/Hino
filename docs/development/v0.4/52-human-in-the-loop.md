# Commit 52 - Human-in-the-Loop

## 问题背景

上一节的工具名称白名单适合 SDK / 管理配置，但普通用户不应知道内部 Tool 名称。用户只描述目标和授权范围；模型选择工具，Harness 决定是否执行。部分操作需要先获得用户的明确同意。

## 权限模式

开发者为 ToolInfo 声明 Capability（read、write、execute）。未声明或不识别的能力按 unknown 处理，MCP 默认 unknown，不采信远端自我声明。CLI 移除 --tool-policy 与 --allow-tools，改为 --permission-mode。默认 approval；原 SDK 白名单与 nil 策略保留兼容，不是普通用户界面。

| 能力 | readonly | approval | auto |
| --- | --- | --- | --- |
| read | Allow | Allow | Allow |
| write / execute | Deny | Ask | Allow |
| unknown | Deny | Ask | Ask |

模式与 Capability 属于可信宿主配置，不由模型生成。Ask 工具仍然暴露给模型，Deny 工具不暴露，但 Executor 始终检查实际调用。

## 执行与审批

Executor 将 ToolCall 与 Registry 中的工具实例和决策绑定。Deny 返回对应 CallID 的失败 ToolResult；Ask 调用宿主提供的 ApprovalFunc，只有明确同意、未取消且没有错误时才执行原调用。ApprovalFunc 接收具体工具定义和原始参数，不能更改参数；不存在回调、拒绝、错误或取消均不执行。批准不缓存，也不提升权限。每次调用继续计入原预算。审批等待消耗 Run 超时，而单工具超时从批准后执行开始。

Ask 工具在 Infos 中标为非并发安全，单批次串行，DAG ToolGate 复用现有互斥机制；CLI 回调额外串行化终端提示。Run 级 Artifact Executor 继续复用配置。未修改 Agent Loop，不引入额外编排。

## CLI

`hino run --permission-mode readonly "排查服务故障"`

`hino run --permission-mode approval "修复问题"`

审批在 Unix 控制终端 /dev/tty 显示操作类别、工具及经过转义的完整参数，输入 y 并回车才允许；空输入、无终端、超时、取消、无法显示完整参数均拒绝。单次审批最长两分钟且受 Run Context 约束。不读取管道 stdin 作为授权，不执行技能脚本。MCP 的发现配置仍属于管理员/开发者接入设置，而非普通用户权限选择。

## 测试和局限

验证模式矩阵、未分类工具、参数绑定、拒绝/异常/取消无副作用、正常读取继续执行、CLI 输入解析及 MCP 集成。现阶段没有文件写入/命令工具；用 Mock 写入 Handler 验证，不假装实际 Coding Agent 已支持修改。终端交互需要本地 TTY 验证。能力分类依赖可信工具实现，不能替代路径校验、命令限制和系统沙箱；审批参数不代表完整副作用预览。暂不支持持久化审批、异步中断恢复、Web 审批，SDK 回调必须自行遵守 Context。

## 学习感悟

人工审批不是让模型询问用户，而是 Harness 在真实副作用前建立授权边界。用户授权行为，开发者定义能力，模型只负责提出调用。
