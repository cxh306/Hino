# Commit 45 - Tool Result Reduction

## 问题背景

工具执行结果可能包含大量日志、配置或文件内容。直接将完整结果写入 History，会造成上下文膨胀及重复 Token 消耗。

## 设计目标

- 限制单条工具结果进入模型上下文时的长度。
- 保留原始工具执行证据。
- 保持工具协议及执行器不变。
- 兼容 ReAct、Plan-and-Execute 和 DAG Agent。

## 核心设计

在 Context Manager 模块中实现 Tool Result Reduction，采用 Head + Tail 截断策略，通过 Unicode Rune 数量限制工具结果长度，并添加明确的截断标记。

原始 ToolResult 保存至 StepRecord，压缩后的 ToolResult 转换为 Tool Message 并写入 History。

## 并发安全

Reduction 使用无共享可变状态的纯函数，不修改原始 ToolResult，可供多个 DAG 子任务并发调用。

## 设计取舍

- 不引入额外的 LLM Summarization。
- 不引入复杂的压缩策略框架。
- 字符数量限制不等同于 Token 预算。
- 保留工具调用标识及错误状态。
- 暂不支持压缩内容的主动检索。

## 已知局限

Head + Tail 可能丢失位于中间的关键证据。原始工具结果仍然保存在内存中，无法解决长期运行中的存储增长问题。

## 后续演进

通过 Artifact Offloading 将大体积工具结果外置保存，并提供按需读取能力。