# Commit 68：Coding Agent Runtime

## 背景与目标

基准为 Commit 67 的 Git Tree `22d966f820eeb3fc90067db762af433224d8360e`。此前五个工具已经允许源码探索、编辑、新建与受控 Go 测试。CLI 的 bootstrap 内嵌整个 workspace 组装，而 RunSucceeded 仅意味着运行正常结束，不能证明用户目标达成。尤其不能从模型最后一句“测试通过”推断真实测试结果。

本节抽取专用应用层，不复制 ReAct Loop，不引入新的 Planner、DAG、预算、权限或执行器。

## 设计

- `applications/coding/profile.go`：统一组装 Workspace、五个原有工具、SystemPrompt、PermissionPolicy、工具超时。所有工具共享同一个 Workspace。CLI 仍负责模型/provider、通用 ContextManager、MCP/skill 检查和 Agent 创建；SDK 可用 Profile 与 runtime.NewAgent 自行构建 Agent。
- `applications/coding/service.go`：`Request{RunID, Goal, OnEvent}` / `Result{Run, Evidence, TaskOutcome, RequireGoTest}`，非 CLI 依赖。基于已有 `runtime.AdaptAgent` 和 `Agent.RunStream`。
- `applications/coding/evidence.go`：确定性分析同一次 standalone ReAct Run 的 StepRecord.ToolResults；不从模型 Answer 推断结果。
- `internal/cli`：workspace standalone react 调用 Service，其他模式（包括 chat、planned、dag）保留原路径；公共工具配置仍复用 Profile。不引入 HTTP API。

```mermaid
flowchart TD
    A[CLI 或 SDK] --> B[Coding Profile]
    B --> C[现有 Agent]
    A --> D[Coding Service]
    D --> E[Router: 是否提供事件回调]
    E -->|否| F[AdaptAgent]
    E -->|是| G[RunStream]
    C --> F
    C --> G
    F --> H[execution: RunResult + error]
    G --> H
    H --> I[Chain: 收集验证证据与结果]
    I --> J[Result: Run / Evidence / TaskOutcome]
```

`compose.Then` 在前一阶段返回 error 时会短路且丢失部分结果，所以执行阶段将 runtime/transport error 保存在 envelope 中，报告阶段完成后再向调用者返回原始 error（errors.Is 可识别）。Router 选择流式或非流式的同一执行能力；流式 sink 失败取消 run 并继续排空事件，避免堵塞生产者。不是由模型选择 agent 或权限。Parallel 不用于本节：证据存在时间顺序，执行阶段与报告阶段也有真实依赖；独立工具并发继续由 Executor 负责。

## 验证语义

`Run.Status` 不变，`TaskOutcome` 只支持 unknown / not_achieved 两种保守状态。`--require-go-test` 是操作者明确给出的必要条件，不从 prompt 猜测意图。默认只报告观察到的证据，缺少测试不影响命令退出码。显式要求时追加指令给模型，仍由原有 ReAct 与权限系统完成实际调用；不偷偷发起额外命令，不增加预算、不自动重跑整个 Agent。

| TestStatus | 证据 |
|---|---|
| missing | 没有记录 run_command 结果 |
| passed | 最新完整记录同时满足 passed=true、exit_code=0 |
| failed | 最新完整记录 passed=false、exit_code>0 |
| stale | 测试之后发生成功或副作用未知的写操作 |
| unknown | 最新命令错误、结果外置、字段缺失或矛盾 |

StepRecord 在 ReAct 中按完成顺序记录；同一批次的 edit_file/write_file/run_command 已被 Executor 串行执行，返回结果保持调用顺序。因此能确定测试是否早于最后一次已知写入。确定未应用的写失败不污染原有测试证据；未知副作用仍保守处理。记录数是写操作次数，不是不同文件数。Offloading 可能使证据不可用，按 unknown 处理，不解析 preview 或伪造完整结果。Reduction 在未启用 offloading 时不改变 StepRecord 原始结果。

当 Run 正常结束且显式要求测试，failed/missing/stale 代表必要条件未达到，TaskOutcome=not_achieved；unknown 代表证据不足。passed 只表明必要条件满足，任意自然语言目标仍然是 unknown。CLI 在 stderr 展示机器证据，在 stdout 保留模型答案；显式验证未通过时返回 ErrVerificationRequired，使 shell 获得非零退出码，不能把 RunSucceeded 当任务成功。SDK 应同时检查 Service.Run 返回的 error 和 Result.VerificationError()。

## 使用

```bash
go build -o bin/hino ./cmd/hino
./bin/hino run --provider ollama --model qwen3.8:27b-q4_K_M \
  --workspace "$workspace" --permission-mode approval \
  --enable-go-test --require-go-test --timeout 10m \
  '修复源码中的错误，不要修改测试，最后运行 Go 测试验证。'
```

只对可信 Go 项目启用命令执行；`go test` 可以执行任意项目测试代码，白名单不是沙箱。`--require-go-test` 仅支持 standalone workspace react，必须同时开启 `--enable-go-test` 且权限不是 readonly。`--stream` 可选。其余模式继续兼容旧行为，不支持新验证门槛。

## 测试及限制

在 Go 1.23.2 的隔离临时 module 中仅复制实际 `evidence.go`、`evidence_test.go` 及原 `schema`、`framework/compose`、`framework/runnable` 源码，使用 `GOTOOLCHAIN=local go test -race -v ./applications/coding ./framework/compose ./framework/runnable`。三组证据顶层测试（含十个顺序子测试、十个非法 JSON 样例及七个 outcome 样例）和现有组件测试均通过。临时 module 不修改 Hino 的 go.mod。

服务集成测试覆盖普通/流式路径、模型虚假成功声明、模型失败保留证据、事件 sink 失败；CLI 测试覆盖缺少证据时退出错误及配置限制。Hino 要求 Go 1.27.4，当前环境自动下载工具链因 DNS connection refused 失败，尚未编译整个应用和运行这些集成测试。本地需要执行：

```bash
go test ./applications/coding ./internal/cli
go test ./...
go test -race ./...
go vet ./...
```

已知限制：工具证据只覆盖单次 ReAct Run，不保证外部进程未修改文件；go test 退出 0 甚至可能没有有效测试，不代表用户目标达成，也不防止修改测试以掩盖问题。命令本身具有副作用，须继续信任 Workspace。无自动重试/回滚，不将 prompt 语义猜测作为验收规则。Commit 69 使用独立 fixture 与确定性断言做任务级 Evaluation。

## 学习感悟

通用 Runtime 负责执行，应用层负责完成标准。真实工具证据优先于模型声明，合理复用组件比增加新的 Agent 模式更重要。
