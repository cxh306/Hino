# AetherAgent — Go Agent Framework & Harness

## 项目描述

从零设计并实现轻量级 Go Agent Framework & Harness，
构建统一模型协议、组件编排、工具执行、DAG 任务调度及运行时治理体系，
通过确定性工程机制提升 Agent 执行的可靠性、
可扩展性与可控性。

## 项目亮点

### 1. 模型协议抽象与多模型路由

设计统一 ChatModel 接口及 Message、ToolCall、
TokenUsage 数据协议，适配 OpenAI 和 Ollama；
基于 Provider Registry 与 Factory 实现模型实例管理，
支持 Planning、Execution、Verification 等阶段
的独立模型选择。

### 2. 通用组件编排框架

基于 Go 泛型设计 Runnable 统一执行协议，
将 Model、Tool 和 Agent 适配为可组合组件，
实现 Chain、Parallel、Router 等编排机制，
通过函数式 Middleware 解耦组件执行与横切能力。

### 3. 工具框架与结构化输出

基于 Go 泛型与反射实现强类型工具封装、
JSON Schema 自动生成及编译缓存，
构建 Tool Registry 与 Executor，
支持参数校验、并发控制及结构化错误反馈。

### 4. Agent Runtime 与任务决策

实现 ReAct、线性 Plan-and-Execute 与 DAG Agent，
通过 Structured Output 生成任务依赖图，
复用 Graph 编译与 Kahn 拓扑排序完成合法性校验，
基于 Ready Queue、有界并发及单写者调度模型
实现依赖感知任务执行、条件路由与强弱依赖失败传播。

### 5. 运行时可靠性与可观测性

构建 Callback、Timeout、Retry、Fallback
及流式事件体系，将执行预算检查下沉至
单次模型调用边界，防止异常恢复绕过资源限制，
在 DAG 子任务间隔离 History 与 Step 记录、
共享线程安全的执行预算及事件序列，
通过原子化预算准入、工具批次并发治理、
Context 取消和执行记录汇总提升运行时可控性。
> 以上描述为项目实现能力，不代表生产部署经验或经过统计验证的性能收益。
> DAG 真实任务成功率及并发性能仍待独立评估。
