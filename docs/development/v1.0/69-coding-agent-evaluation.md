# Commit 69 — Coding Agent Evaluation

## 问题背景

Commit 68 的 Coding Service 已经能够提取真实的工具证据，并明确区分 Run 正常退出和任务目标是否达成。不过单次执行报告不能用来比较 Agent 的质量，更不能证明自然语言目标全部完成。本节使用固定、狭义可验证的合成任务，对实际文件系统状态与工具证据执行确定性评价，不调用另一个 LLM 评分。

## 基准与设计

基准 Git Tree：`4630ba3bda6d477c50de1e40371a44d71743b678`（Commit 68）。原有 `hino eval` 的诊断任务保持不变，新增 `--suite coding`。不修改通用 Runtime、Executor、Runnable 接口及依赖。

`applications/coding/evaluation` 持有固定任务、独立试验、文件检查、证据判断、指标聚合。`internal/cli/coding_eval.go` 将每次试验映射到已有 `buildAgent` 和 `coding.NewService`，并转换真实 `RunResult`、`Evidence`。每个试验使用新的 Agent、Registry 和临时工作区，查找任务使用 readonly，创建任务使用 auto 但不注册命令工具；修复任务使用 auto 并注册 Go 测试工具。命令执行必须由调用者显式提供 `--enable-go-test`，不接受用户的真实项目路径。**合成工作区不是沙箱**：模型可以生成随后被 Go 工具链执行的代码；仅在可信、隔离的环境使用，不应将 auto 当成生产审批策略。

| 任务 | 验收条件 |
|---|---|
| lookup | SearchCode 和 ReadFile 的成功证据、精确答案 73、源文件不变 |
| create | flags.go 完全匹配指定内容，原有 go.mod 不变，没有额外文件 |
| repair | 失败测试→成功 EditFile→成功测试证据，最终源码完全匹配修复目标，原始测试和 go.mod 不变，没有额外文件，最新测试证据不是 stale |

每个任务还要求 Runtime 成功结束。最终文件检查拒绝额外目录项、符号链接、非普通文件、大小不符及内容差异。它是固定小型 fixture 的检查，不是恶意并发文件系统操作的防御或快照机制。修复任务通过真实命令证据及独立最终内容检查判断，不另行执行生成的代码；最终测试文件一致不证明它从未被临时修改。

## 编排设计

每个 trial 通过 `compose.Then(prepareAndExecute, grade)` 执行。错误保存在 envelope 中，确保失败也能产生评估报告。外层 `compose.Parallel` 每批最多 4 个 trial，默认 1；普通失败作为 Outcome 返回而非 fail-fast 的 error。保持结果顺序稳定。父 Context 取消后不启动新批次；将真实父 Context 传给每个 trial，join 使用 WithoutCancel 只为保留已启动的试验报告，Runner 必须遵守真实 Context，无法强制取消不合作的 Runner。每个试验从准备开始计入超时并在结束时清理临时工作区。本方案是有同步屏障的批次并行，不是滚动 Worker Pool；不需要 DAG 调度。

## 指标

每次试验记录 runtime_status、passed、reasons、test_status、模型/工具调用次数、已观察 Usage 与完整试验耗时。Report 汇总 planned、executed、passed、success_rate（passed/executed；无已执行试验时为 0）、总 Usage、总调用量及墙钟耗时。失败试验也计入指标。取消或存在未通过任务时 CLI 返回非零退出码，同时输出已有 JSON 报告。耗时以 ns 表示。并行耗时不能用各 trial 耗时简单相加。

## 使用

```bash
go build -o bin/hino ./cmd/hino
./bin/hino eval --suite coding --provider ollama --model qwen3.8:27b-q4_K_M --enable-go-test --repeat 1 --parallel 1 --timeout 10m > coding-eval.json
```

`--repeat` 1–20，`--parallel` 1–4。目前只评估 ReAct（使用 Commit 68 的 Coding Service），不声称 Planned 或 DAG 的效果差异。默认串行避免本地模型资源竞争。命令工具仍使用 Commit 67 的限制，Go 工具链和依赖需提前准备。当前三项任务仅用于回归验证，不是通用编码能力基准，更不能把脚本化 Mock 的成功率写成真实模型成功率。

## 实际验证

当前环境 Go 1.23.2，实际仓库要求 Go 1.27.4。将原样新增 evaluation 包和已有 schema/compose/runnable 复制到独立 Go 1.23 临时 module，执行 `GOTOOLCHAIN=local go test -race -v ./applications/coding/evaluation ./framework/compose ./framework/runnable`：evaluation 6 个顶层测试（含 8 个反例子测试）通过，compose 与 runnable 也通过。测试使用真实临时目录和可控 Runner，验证 9 次试验、并发上限 2、指标汇总、工作区隔离与清理、假成功、超时、取消后的报告保留及非法选项。

真实执行 `go test ./...` 失败于下载 Go 1.27.4 的 DNS connection refused，未进入项目编译。新增 `TestCLICodingEval` 仅 Mock HTTP 模型，使用真实 Coding Service、工具和 Go 测试命令；该集成测试及真实模型评估尚未运行。本地验证：`go test ./applications/coding/evaluation ./applications/coding ./internal/cli`，然后 `go test ./...`、`go test -race ./...`、`go vet ./...`。

## 学习感悟

Agent 评估不能依赖最终回答或 Run 状态。固定任务、可独立验证的结果、受控并发和真实资源指标，才能把主观体验转化为工程证据。
