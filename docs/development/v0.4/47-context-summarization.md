# Commit 47 - Context Summarization

## 问题背景与设计

单条工具结果受限仍不能防止多轮 History 累积。Rolling Summary 按估算输入 Token 预算比例触发，保留 System Prompt、原始目标、最近用户目标和完整 Assistant / Tool 执行单元；选择能完整放入摘要请求预算的旧前缀。新摘要替换旧摘要，不累计多份；摘要作为历史数据而非系统指令。

Runtime 复用 `executeTurn`、PhaseSummary、模型预算、Usage、StepRecord 与事件，不启用工具或递归摘要。保留真实已知 Artifact ID；仅当有效摘要缩小请求估算 Token 数时替换 History，失败不覆盖旧历史。DAG 子任务独立摘要，共享全局调用预算。原始执行记录不随摘要删除。

CLI 默认关闭，`--summarize` 启用，`--summary-trigger-ratio` 默认 0.75，`--summary-keep-recent` 默认 2，`--summary-max-output-tokens` 默认 1024，可使用 `--phase-model summary=<model>`。

## 测试与局限

验证触发阈值、完整 ToolCall 边界、滚动替换、预算、失败保留历史、Artifact 引用与 DAG 隔离。模型摘要有额外成本及信息损失，无法保证永不溢出；仅在执行循环尝试一次，其他阶段使用原有预算检查。不等同于跨 Run Memory 或 Session。完整回归状态见 V0.4 Evaluation。
