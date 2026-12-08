# Hino (AetherAgent) — Go Agent Framework & Harness

## 项目描述

从零设计并实现轻量级 Go Agent Framework & Harness，覆盖多模型接入、组件编排、工具执行、DAG 任务调度、上下文工程及生产运行时治理，通过确定性工程机制提高 Agent 执行的可控性、可扩展性与可验证性。

## 项目亮点

### 1. 模型抽象与组件编排

设计统一 ChatModel / StreamingChatModel 接口及消息、工具调用、TokenUsage 协议，适配 OpenAI、Ollama；通过 Provider Registry、Factory 与阶段路由支持规划、执行、验证和摘要独立模型选择。基于 Go 泛型构建 Runnable、Chain、Parallel、Router 等通用编排原语，提供函数式 Middleware 与 Callback；不强制 Runtime 使用全部编排组件。

### 2. 工具框架与外部能力扩展

基于 Go 泛型与反射实现强类型工具封装、JSON Schema 生成及编译缓存，统一工具注册、参数校验、并发执行与结构化错误反馈；实现最小 MCP HTTP 客户端与动态 Schema 适配，将外部工具接入现有 Tool 接口，并通过本地 Skill Catalog 与按需加载实现任务操作规范的模块化管理。

### 3. Agent Runtime 与 DAG 调度

实现 ReAct、Plan-and-Execute 与 DAG Agent，使用结构化输出生成任务依赖图，通过拓扑校验、Ready Queue 和有界并发进行依赖感知调度；隔离子任务 History 与 StepRecord，共享全局执行预算、事件序列及必要 Run 资源，统一汇总执行证据和 Usage。Graph 提供条件路由及强弱依赖策略，当前 DAG Agent 使用普通依赖和 Fail-Fast。

### 4. 上下文工程与记忆管理

实现工具结果首尾截断、Run 级 Artifact 外置存储与分页读取，降低大结果对模型上下文及长期步骤记录的占用；基于输入预算触发滚动摘要，保留原始目标、完整工具调用边界和关键 Artifact 引用；支持显式跨 Run 本地记忆、关键词检索与预算约束下的请求级注入。

### 5. 运行时可靠性与权限治理

通过单次模型调用预算准入、Timeout、Retry、Fallback、流式生命周期事件及 ToolGate 控制执行资源；在 Executor 边界引入工具能力分类、只读/审批/自动权限模式及单次人工授权，拒绝未经授权的调用，将模型决策与实际执行权限分离。支持多轮 Session、本地对话持久化与独立 ReAct 安全边界 Checkpoint，恢复历史和已消耗预算，拒绝未知副作用的自动重放。记录模型尝试及工具批次观测，基于固定任务、答案与工具证据进行确定性评估，并支持按调用估算 Token 成本。

> 以上为 V0.5 课程交付的设计与实现目标，须与最新本地集成源码及测试结果核对后使用；不声称生产部署经验、Exactly-once、任意崩溃恢复、完整 MCP 标准或未经测量的收益。
