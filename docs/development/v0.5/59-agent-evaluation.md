# Commit 59 - Agent Evaluation

## 问题背景

RunSucceeded 仅表示运行时正常结束，不代表用户目标已经完成。V0.3 真实诊断曾出现必要文件读取失败、Verification 通过但实际任务失败的问题。Commit 58 的 Observability 能统计执行成本，但不能判断答案质量。

## 最小设计

在 Runtime 之外新增 `harness/evaluation`。Case 定义固定目标、预期答案与所需证据；Runner 使用现有 Run/RunPlanned/RunDAG；Grade 直接读取 RunResult，不调用 LLM。三项固定任务使用独立临时目录中的合成配置和日志，不依赖实际端口监听状态。预期答案不写入用户目标；对照结果时要求最终文本（允许首尾空白）完全匹配。

- configured-port：读取配置，回答 `19473`。
- startup-error：读取日志，回答 `EVAL_BIND_42`。
- config-and-log：读取两项证据，回答 `19473|EVAL_BIND_42`。

通过条件：运行正常结束、最终答案精确匹配、每项必要工具结果成功且与同一 Step 中对应的 ToolCallID、工具名称、请求路径和内容匹配。工具错误后若修正并取得正确证据，仍可通过。不把模型自评或仅出现工具名称作为通过依据。不读取历史摘要推断工具成功。

## 执行与统计

顺序执行每个 Case，每次使用新的 RunID，每个任务独立超时及预算。失败不会终止其他 Case；父 Context 取消时终止并保留已尝试结果。输出 JSON 报告，包含 provider/model/mode、预算设置、已计划及已执行数、通过数、成功率（通过数/已执行数）、失败原因、TokenUsage、耗时、模型及工具观测数据。有未通过的任务时 CLI 返回错误，可用于 CI 门禁。运行成本与任务是否通过分开统计。

```bash
go build -o bin/hino ./cmd/hino
./bin/hino eval --provider ollama --model qwen3:8b --mode react --repeat 3 > react-report.json
./bin/hino eval --provider ollama --model qwen3:8b --mode dag --repeat 3 > dag-report.json
```

每次运行只使用本地合成数据，固定 readonly，不启用 Memory、MCP、Skills、Offloading 或 Session/Checkpoint。原有只读 query_port 仍可见，但任务不需要实时查询，评分不依赖它。模式间对比时使用相同模型、预算与重复次数。

## 测试

Grade：正确答案但无工具证据、错误工具结果、错误路径/CallID、错误答案、Runtime 失败、可恢复工具错误。Run：独立 RunID、失败继续、成功率、重复与取消。CLI：使用 HTTP MockModel 配合真实内置工具，分别验证正常通过和猜答案失败。真实模型评测需要本地模型环境，Mock 不证明模型能力。

## 局限

三个合成任务仅衡量有限的配置/日志读取及证据使用能力，不代表通用 Agent 成功率。精确文本格式便于判定，但可能把语义正确、格式不符的回答判为失败。当前无开放式答案评审、真实环境端口诊断评估、数据集管理、并行评测或 LLM-as-Judge；也不追求最大覆盖率。固定的可预知样本不能抵御针对测试的投机。报告不包含原始工具正文或模型回答，不适用于完整 trace 调试。

## 学习感悟

Agent 评估必须把运行成功与任务成功分离，用可核验的答案和工具证据构建独立验收标准，并结合实际成本进行比较。
