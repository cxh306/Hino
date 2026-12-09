# Hino — Go Agent Framework & Harness

## 项目描述

从零设计并实现轻量级 Go Agent Framework & Harness，覆盖统一模型协议、类型安全组件编排、工具扩展、Agent Runtime、上下文工程与运行时治理，并构建 Coding Agent 验证框架的实际应用能力。

## 简历亮点（五条）

- **模型抽象与组件编排：**设计统一 ChatModel / StreamingChatModel、消息、ToolCall 和 TokenUsage 协议，适配 OpenAI/Ollama，支持 Provider 工厂与阶段模型路由；基于 Go 泛型实现 Runnable、Chain、Parallel、Router、Middleware 和 Callback，并在 Coding Service/Evaluation 中复用。
- **工具框架与执行治理：**基于泛型、反射及 JSON Schema 编译缓存构建强类型工具与统一执行器，支持参数校验、能力分级、并发控制及人工审批，接入最小 MCP HTTP 与按需 Skill 加载，区分确定未提交与未知副作用，避免盲目重复执行。
- **Agent Runtime 与可靠性：**实现 ReAct、Plan-and-Execute 及可选依赖感知 DAG 调度，共享执行预算、取消及流式事件；提供模型尝试观测、有限 Retry/Fallback、Session 本地持久化及完整轮次边界 Checkpoint，拒绝不确定操作的自动重放。
- **上下文工程：**实现 Token 预算、工具结果 Reduction、Run 级 Artifact Offloading 与分页读取、滚动摘要及显式跨 Run Memory，维护完整工具消息边界与关键信息引用，在有限输入预算内组织长期任务上下文。
- **Coding Agent 与质量评估：**构建工作区受限搜索/读取、唯一文本编辑、原子无覆盖创建和显式启用的 Go 测试工具；基于实际工具证据区分运行状态与任务完成条件，识别过期测试证据，使用独立 Workspace、确定性 Grader 和有界并行 Trial 衡量任务质量、Token 与延迟。

## 使用边界

这是课程项目的实现与设计总结，不是企业生产部署经历。独立核心测试与完整集成验收须分别描述；用户提供的两次真实 Coding Evaluation 为 0/3，不声称成功率或性能提升。Workspace 不是 OS sandbox，Checkpoint 不是任意崩溃恢复或 exactly-once，DAG 不是默认 Coding 路径。正式投递前以本地代码、测试结果及能现场解释的设计取舍为准。
