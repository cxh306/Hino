# Commit 61 - Token Accounting & Cost Analysis

## 问题背景

RunResult.Usage 汇总了 Token，但 Planning/Task/Summary 等阶段可能使用不同模型，Retry/Fallback 也可能产生费用。单一总 Token 数无法代表推理成本。Commit 58 已记录 ModelAttempt 的 Component 和 Usage，直接复用，不增加运行时计数器。

## 实现

新增 `RunResult.EstimateCost(map[string]ModelRate)`。调用者使用逻辑 Component（如 `react.primary`、`react.fallback`、`planning.primary`）映射实际使用的模型及其每百万 Token 美元费率。Model 字段是调用者提供的名称，不是自动检测的供应商身份。当前实现不获取在线价格，不修改模型调用、CLI 或预算，也不将估算值视作账单。

支持的用量语义：InputTokens 包含互斥的 CacheReadTokens 和 CacheWriteTokens；OutputTokens 包含 ReasoningTokens。普通输入为 InputTokens 减去两类缓存 Token。费用是普通输入、缓存读、缓存写和全部输出各自乘以费率后相加，再除以一百万。对于不同的供应商协议，必须先正确归一化或另行定义计费规则；当前不支持独立额外计费的推理 Token、独立缓存写入、非 Token 费用、阶梯或批量折扣。

按每次 ModelAttempt 计算，失败但报告了 Usage 的尝试也参与。未返回 Usage 与零 Token 在现有结构中无法区分，保守标记为缺失；没有费率不能默认免费。调用计数与观测数量的差额、用量汇总不一致均使 Complete 为 false。EstimatedUSD 是已计价部分的小计，不是缺失部分为零。显式零费率可表示不计算 API Token 费用的本地模型，但不代表硬件和电力免费。使用 float64 进行分析估算，非财务记账。

```go
report, err := result.EstimateCost(map[string]runtime.ModelRate{
    "react.primary": {Model: "example-a", InputUSD: 2, OutputUSD: 8, CacheReadUSD: 0.5, CacheWriteUSD: 3},
    "react.fallback": {Model: "example-b", InputUSD: 5, OutputUSD: 15, CacheReadUSD: 1, CacheWriteUSD: 6},
})
```

示例费率完全虚构。调用方必须保证费率、模型映射和包含式统计约定在整个 Run（含 Checkpoint 恢复段）有效。如果恢复时改变了模型或价格，逻辑 Component 不足以区分，不能声称完整计价。旧检查点缺少 ModelAttempts 时返回不完整估算。

## 验收

```bash
go test -race -v ./harness/runtime/ -run EstimateCost
go test -race ./...
```

测试涵盖缓存及推理 Token 不重复计费，重试及备用模型费率，缺失观测/用量/费率，显式零价格，负值、非有限价格和无效用量。

## 边界

本节不新增 Pricing Registry、成本中间件、CLI 参数或自动账单同步。费率由 SDK 调用方提供。Evaluation 可在调用侧使用本方法分析实际 RunResult；当前 eval JSON 不含逐次 ModelAttempt，故不声称现有报告可直接还原多模型成本。需要在下一次版本整合时以最新真实源码做全项目测试。

## 学习感悟

Token 统计与计费是不同问题。按模型尝试归属用量、避免重复计算缓存及推理 Token，并明确未知费用，才能形成可解释的成本估算。
