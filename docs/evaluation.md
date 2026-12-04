# Agent Evaluation

## 1. Objective

验证 AetherAgent V0.1 的真实模型执行能力，
并观察 Planner、Executor 和 Synthesis 优化后的表现。

## 2. Environment

- Model: Qwen3:8B
- Provider: Ollama
- Execution Mode: Plan-and-Execute
- Streaming: Enabled
- Context Window: 16384
- Max Output Tokens: 2048
- Max Model Calls: 30
- Max Tool Calls: 20
- Timeout: 10m

## 3. Test Task

读取 server.json 和 server.log，
检查配置中的端口当前是否被占用，
综合分析服务启动失败的原因。

## 4. Experimental Results

| Metric | Run 1 | Run 2 | Run 3 |
|---|---:|---:|---:|
| Model Calls | 12 | 10 | 9 |
| Tool Calls | 5 | 3 | 3 |
| Input Tokens | 18038 | 9869 | 7524 |
| Output Tokens | 6509 | 4572 | 3678 |
| Total Tokens | 24547 | 14441 | 11202 |
| Duration (s) | 144.56 | 96.72 | 76.92 |
| Status | succeeded | succeeded | succeeded |

## 5. Initial Problems

### Redundant Planning

Planner 可能生成职责重叠的子任务。

### Repeated Tool Calls

子任务可能提前完成后续任务的工作，
导致重复执行工具。

### Context Expansion

全局 History 与 Completed Reports
存在重复注入问题。

### Conversational Task Reports

Executor 可能将自己当成对话助手，
生成无意义的用户追问与后续建议。

### Verification Limitations

Verifier 可能错误接受证据不足的候选答案。

## 6. Optimization

本阶段围绕以下方向进行调整：

1. 明确 Executor 的子任务职责。
2. 避免重复执行已经完成的工作。
3. 减少 Planner 的冗余计划。
4. 缩短子任务执行报告。
5. 明确 Synthesis 的证据约束。
6. 修复流式文本输出问题。

## 7. Observed Improvements

相比第一次运行，第三次运行：

- Model Calls: 下降 25.0%
- Tool Calls: 下降 40.0%
- Input Tokens: 下降 58.3%
- Output Tokens: 下降 43.5%
- Total Tokens: 下降 54.4%
- Duration: 下降 46.8%

## 8. Remaining Problems

第三次运行仍存在潜在冗余子任务。

部分任务报告重复已有结论，
且随着任务推进，输入上下文仍可能持续增长。

最终答案中的进程归属、历史故障因果关系、
替代端口可用性等结论仍需要严格的证据约束。

## 9. Experiment Limitations

当前实验仅包含三次真实运行。

没有对每一版本进行多次独立重复实验，
也没有严格控制全部运行环境与修改变量。

因此：

- 结果不是标准化 Benchmark。
- 性能变化不能完全归因于 Prompt 优化。
- RunSucceeded 不等同于事实正确。
- 尚未建立独立的任务成功率评估体系。
- 最终答案需要与原始 ToolResults 进行核对。

后续将通过 Agent Evaluation 建立固定测试集、
确定性验收规则以及多轮对照实验。

# V0.2 Evaluation

## 1. Evaluation Goals

验证 V0.2 新增能力是否破坏原有 Runtime 行为。

重点验证：

- 单模型执行兼容性
- 阶段级模型路由
- Retry 和 Fallback
- 执行预算
- Streaming 一致性
- TokenUsage 统计
- AgentEvent 生命周期

## 2. Unit Tests

| Test Category | Status |
|---------------|--------|
| Runnable | Pending |
| Component Adapter | Pending |
| Chain | Pending |
| Parallel | Pending |
| Router | Pending |
| Middleware | Pending |
| Callback | Pending |
| Retry / Fallback | Pending |
| Model Factory | Pending |
| Phase Model Routing | Pending |
| Runtime Integration | Pending |
| CLI | Pending |

## 3. Regression Tests

```bash
go test ./...
go test -race ./...
go vet ./...
```

## 4. Test Coverage

```bash
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

实际覆盖率：待填写。

## 5. Real Model Evaluation

### Task

读取 server.json 和 server.log，
检查配置中的端口当前是否被占用，
综合分析服务启动失败的原因。

### Configuration

- ContextWindow: 16384
- MaxOutputTokens: 2048
- MaxModelCalls: 30
- MaxToolCalls: 20
- Timeout: 10m

### Model Allocation

| Phase | Single Model | Multi Model |
|-------|--------------|-------------|
| Planning | qwen3:8b | qwen3:14b |
| Task | qwen3:8b | qwen3:8b |
| Synthesis | qwen3:8b | qwen3:8b |
| Verify | qwen3:8b | qwen3:14b |
| Replan | qwen3:8b | qwen3:14b |

### Results

| Metric | V0.1 Historical Run | V0.2 Single | V0.2 Multi |
|--------|---------------------|-------------|------------|
| ModelCalls | 9 | Pending | Pending |
| ToolCalls | 3 | Pending | Pending |
| InputTokens | 7524 | Pending | Pending |
| OutputTokens | 3678 | Pending | Pending |
| TotalTokens | 11202 | Pending | Pending |
| Duration | 76.92s | Pending | Pending |
| Verification | Passed | Pending | Pending |

V0.1 数据来自单次历史运行，不代表平均性能。

## 6. Reliability Evaluation

| Scenario | Expected Behavior | Result |
|----------|-------------------|--------|
| Temporary model error | Retry and recover | Pending |
| Primary model unavailable | Invoke fallback | Pending |
| Retry budget exceeded | Stop execution | Pending |
| Fallback budget exceeded | Stop execution | Pending |
| Model timeout | Apply recovery policy | Pending |
| Parent context canceled | Stop execution | Pending |
| Partial stream failure | No transparent retry | Pending |
| Failed response with usage | Preserve usage | Pending |

## 7. Conclusion

待实际测试完成后填写。

不使用未经验证的数据声明性能提升。

模型 Verification 通过不等同于真实任务成功，
需要结合实际工具证据判断结果正确性。