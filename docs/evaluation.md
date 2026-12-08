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
# V0.3 Evaluation

## 1. Evaluation Goals

验证 Graph Engine、DAG Planner、并发 Agent Runtime 及 CLI 的集成行为，区分执行链路成功与真实任务成功。

## 2. Unit Tests and Regression

| Test Category | Status |
|---------------|--------|
| Graph Compile / Cycle Detection | Pending |
| Concurrent Scheduler / Cancellation | Pending |
| Conditional Edge / Failure Policy | Pending |
| DAG Planner / Builder | Pending |
| Shared Budget / Event Sequencing | Pending |
| DAG Task Isolation / Usage Aggregation | Pending |
| CLI DAG / Streaming | Pending |
| ReAct / Planned Compatibility | Pending |

Pending 表示尚未取得当前最终版本的完整本地通过记录，并非没有测试代码。

```bash
go test -race -count=20 ./framework/graph/...
go test -race -count=20 ./harness/runtime/...
go test -race ./internal/cli/...
go test -race ./...
go vet ./...
go build ./...
```

## 3. Test Task

复用服务故障诊断场景：读取 server.json、server.log，检查配置中的端口是否被占用，并基于证据解释故障原因。

仓库已有 `testdata/configs/server.json` 与 `testdata/logs/server.log`，配置端口为 11434，日志包含历史 bind 错误。

复测必须通过 `--config-root ./testdata/configs` 和 `--log-root ./testdata/logs` 指定允许读取的目录，并以实时工具结果核对当前端口状态。不能从历史日志单独推断当前进程归属或实际故障因果关系。

## 4. Observed DAG Run

以下数据来自 Commit 44 课程中用户提供的单次实际 CLI 输出；原始 ZIP 中没有这份运行记录，模型及环境完整参数未提供。

| Metric | Observed Run |
|--------|--------------|
| Mode | DAG |
| Tasks | 3 |
| Model Calls | 8 |
| Tool Calls | 2 |
| Input Tokens | 4610 |
| Output Tokens | 2844 |
| Total Tokens | 7454 |
| Duration | 61.571299083s |
| Runtime Status | succeeded |
| Verification | passed=true |
| Actual Task Success | Failed |

| Task | Dependency | Runtime Status | Duration | Actual Outcome |
|------|------------|----------------|----------|----------------|
| 1: 读取配置 | None | succeeded | 18.064291875s | 无法读取 server.json |
| 2: 读取日志 | None | succeeded | 24.267993875s | 无法读取 server.log |
| 3: 检查端口 | 1 | succeeded | 11.437203292s | 缺少端口配置，未完成检查 |

成功节点提交顺序为 `1 -> 2 -> 3`。文件读取失败的具体根因没有从日志得到确认，不将路径错误当作既定事实。

该案例证明 CLI、规划、调度及结果输出链路可运行，但必要工具证据缺失，任务实际失败，且模型 Verification 误判。仅凭这次输出不能确认并发收益或 Usage 是否完全无遗漏。

## 5. Linear vs DAG Comparison

使用同一模型、工具配置、用户目标与预算，分别执行多次，记录中位耗时和实际任务成功率。先完成正常场景验收，避免将失败运行与成功运行作性能对比。

| Metric | Linear | DAG |
|--------|--------|-----|
| Successful Task Runs | Pending | Pending |
| Median Duration | Pending | Pending |
| Model Calls | Pending | Pending |
| Tool Calls | Pending | Pending |
| Input Tokens | Pending | Pending |
| Output Tokens | Pending | Pending |
| Actual Task Success Rate | Pending | Pending |

## 6. Acceptance Criteria

- [ ] 全量回归、Race Detector、go vet 及 build 通过。
- [ ] 配置及日志读取成功，实时端口查询完成，最终结论与工具证据一致。
- [ ] 验证全局预算、任务依赖、取消回收及事件归属。
- [ ] 非流式、流式 DAG 与原有模式兼容。
- [ ] 将必要工具失败但 Verification 通过的案例纳入后续 Evaluation。

## 7. Conclusion

V0.3 已观察到 DAG 执行链路运行成功，但尚未确认真实任务的正常路径通过及完整回归。执行状态、模型验证与用户目标完成度必须分别评估。不依据单次失败运行声明性能提升。


# V0.4 Evaluation

## 1. Evaluation Goals

验证上下文治理、跨 Run 记忆、外部能力扩展和工具授权，不用 Runtime 状态替代业务成功。以下为源码中已有测试及发布验收计划，不是新获得的通过记录。

| Category | Representative test / check | Current release status |
|---|---|---|
| Reduction | TestReduceToolContentUnicode | Pending |
| Offloading / paging / DAG isolation | TestAgentArtifactOffloading, TestArtifactRunIsolationAndDAGSharing | Pending |
| Rolling summary / artifact references | TestAgentRollingSummary, TestSummaryPreservesArtifactReferencesAcrossRolls | Pending |
| Cross-run memory / budget | TestMemoryReActAcrossRuns, TestMemoryBudgetAndPhase | Pending |
| MCP | TestCLIMCPToolExecution | Pending |
| Skill activation | TestCLISkillActivation | Pending |
| Permission / approval | TestRunArtifactPermission, TestModeApprovalExecution, TestApprovalIsPerCall | Pending |
| Original ReAct / Planned / DAG & streaming | Full project regression | Pending |
| Actual TTY and real LLM | Local manual acceptance | Pending |

本轮实际执行 `GOTOOLCHAIN=local go test -race ./...`，因 Go 1.23.2 低于项目要求的 Go 1.27.4 在启动阶段失败；没有完整 Go 测试结果。此前交付时的独立包测试不作为当前 release 的全量通过证据。

## 2. Local Acceptance

```bash
go test -race ./harness/artifact/... ./harness/contextmgr/... ./harness/memory/... ./harness/skill/...
go test -race ./components/mcp/... ./components/tool/...
go test -race ./harness/runtime/... ./internal/cli/...
go test -race ./...
go vet ./...
go build ./...
```

用同一模型、目标、文件、预算和权限模式比较默认与启用上下文治理的运行。记录 ToolCalls、ModelCalls、输入/输出 Token、耗时、历史及证据完整性。可分别开启特性定位影响；摘要需要可压缩历史且超过阈值，Artifact 需要结果超过 Rune 限制，短任务未触发不代表功能失败。

验收重点：

- 原始日志内容能通过同 Run 的 artifact ID 分页恢复；不同 Run 无法读取对方文件；保存失败不丢证据。
- 摘要保持工具调用协议、原始目标、已知 Artifact 引用；模型调用计费；失败不替换有效 History。
- Memory 跨 Run 可检索，预算不足跳过；历史经验不能作为当前端口状态证据。
- 使用自然语言任务检验 Skill 自主选择，Mock 只验证加载链路；不要求每次真实模型都选择技能。
- MCP 初始化、发现和工具调用正确；未批准未知 MCP 工具没有远端执行副作用。
- ReadOnly 禁止未授权副作用；Approval 必须确认具体调用，拒绝及取消后 Handler 不执行。
- 服务诊断必须取得配置、日志与实时端口证据；不要依据历史 bind 日志或模型 Verification 独自判断任务成功。

## 3. Measurement Record (pending)

| Metric | Baseline | Advanced Harness |
|---|---|---|
| Actual task success | Pending | Pending |
| Model calls | Pending | Pending |
| Tool calls | Pending | Pending |
| Total input tokens | Pending | Pending |
| Total output tokens | Pending | Pending |
| Duration | Pending | Pending |
| Required evidence complete | Pending | Pending |

重复运行后记录样本数及实际统计；不预设 Token 降幅、成功率或加速比例。


# V0.5 Evaluation

以下为集成验收计划，非本轮通过记录。

| 能力 | 验收目标 | 状态 |
|---|---|---|
| Session | 成功轮次可见，失败不提交，预算独立 | Pending |
| Persistence | 重启恢复，旧快照保护，协作锁 | Pending |
| Checkpoint | safe-point 恢复、预算恢复、in_flight 拒绝 | Pending |
| Observability | 重试/降级、DAG 合并、失败及恢复数据 | Pending |
| Evaluation | 答案与成功证据同时满足，猜测答案失败 | Pending |
| Retry safety | 未知副作用不自动续跑 | Pending |
| Cost | 费率、缓存、缺失用量、完整性标记 | Pending |

```bash
go test ./...
go test -race ./...
go vet ./...
go build -o bin/hino ./cmd/hino
for mode in react planned dag; do
  ./bin/hino eval --provider ollama --model qwen3:8b --mode "$mode" --repeat 3 > "$mode-report.json"
done
```

每种模式计划执行 9 个 Run。eval 失败时保留 JSON 报告并记录退出状态。记录实际执行数、通过数、失败原因、用量和耗时；取消的部分报告不与完整报告直接比较。每个成功任务的已知成本仅在费率、覆盖率及模型映射一致时可比较。当前 eval JSON 不包含完整逐次用量，成本分析需 SDK 的 RunResult。没有真实模型结果时保持 Pending。
