# Commit 67 — RunCommand：受控 Go 测试执行

## 基准与问题

基准是 Commit 66 的 Git Tree `349da7302e14ec4652148978b3c592d2b4d29a60`，包含 Commit 65 binary 测试修复。原始工具只能搜索、读取、修改和创建文件；重新读取只能证明内容发生改变，不能证明 Go 项目通过编译和测试。本节以最小命令执行能力闭合 ReAct 的修改—验证—修复循环，不新增 Agent 类型或 DAG 调度。

## 协议与权限

CLI 必须显式指定 `--workspace <trusted-dir> --enable-go-test` 才会注册工具（readonly 不注册）。继续复用 GenericTool、SchemaRegistry、Executor、CapabilityExecute 和现有权限策略；approval 每次审批，auto 为显式启用后的自动授权。模型只可提供 `{"command":"go test ./..."}`，业务层进行完整字面值校验，不接受 Shell、额外参数、其他可执行文件、工作目录、环境变量、包路径等模型控制输入。可信 Go 可执行文件在注册阶段通过操作者 PATH 解析为绝对路径。实际参数固定为 `test -count=1 -timeout=90s ./...`，工作目录是 Workspace 根目录。

`-count=1` 禁用 Go 测试结果缓存（编译缓存仍可复用）。`-timeout=90s` 是测试二进制的时间约束，不是整个命令的全局约束。通过 `GOENV=off`、空 GOFLAGS、`GOWORK=off`、`GOTOOLCHAIN=local`、`GOPROXY=off`、`GOSUMDB=off`、`GOVCS=*:off`、`CGO_ENABLED=0` 等固定环境配置限制 Go 工具链行为，仅继承 PATH、HOME、TMPDIR 和 Go 缓存相关环境，避免直接将 API Key 等环境变量传给子进程。需预先安装匹配的 Go 工具链并准备依赖缓存，CGO 相关测试可能不可用。关闭 sumdb 在线验证不代表依赖经过新的可信验证；使用操作者认可的本地缓存。

**不是沙箱。** `go test` 会执行测试、init、项目及依赖代码；代码可通过当前 OS 用户权限读写工作区外路径、访问网络、读取用户目录或启动其他进程。os.Root 无法约束子进程。环境清单、Go 离线配置、命令白名单、审批均不能替代操作系统隔离。只在可信项目中显式开启，默认不暴露该工具；不应在未知仓库启用 auto。企业级不可信代码执行需要容器/VM、最小权限、网络及资源隔离等独立设计。

## 执行生命周期与超时

`run_command.go` 处理工具协议和 Workspace 写互斥。`command_process.go` 处理固定 argv、环境、进程生命周期和有界结果。使用 `exec.CommandContext` 而非 `sh -c`，macOS/Linux 的进程组使取消时能终止普通 Go 编译和测试子进程；`WaitDelay=1s` 限制正常退出后管道等待。独立命令上下文最多 120 秒，启用工具时 CLI 的 Executor 单工具超时统一调整为 150 秒，为清理与编码留出余量；不启用时仍使用原来的 30 秒默认值。Run 的 context deadline 始终优先。SDK 自行注册时需要为 Executor 配置合适的超时（推荐 `CommandExecutorTimeout`）。同一个 Workspace 实例通过 writeMu 将命令与写操作串行化，不能约束其他进程；Mutex 等待不可取消，只适合现阶段的单用户 CLI。命令在正常退出后仍可能留下主动逃逸或关闭输出管道的后台进程，不承诺清理任意恶意进程树。

输出合并 stdout/stderr，保存最多 8192 字节前缀，超过后继续消费管道而不是阻塞子进程，标记 `truncated`；非法 UTF-8 替换为 `?`。上限针对原始输出，不是最终 JSON 编码长度或模型 Token 上限；截断可能隐藏末尾诊断。未增加 CPU、内存、磁盘和网络隔离。

## 结果语义

正常退出（包含非零退出码）返回结构化 `RunCommandOutput`：`exit_code`、`passed`（仅退出码为 0 时 true）、`output`、`truncated`。Go 测试断言或编译失败是工具正常观察到的结果，不是工具执行错误，模型可依据输出修复源码，再重新运行测试。正常退出不证明命令没有副作用，也不证明用户目标已经完成；没有测试的包也可能返回 0。Context 超时、取消、信号中断、无法确认的 I/O 等仍保守地返回错误，不做盲目重试。白名单拒绝和 cmd.Start 失败使用上一节 `ErrToolNotApplied`；如果上下文已经取消，现有 Executor 仍按其保守策略处理。

本节不改变 RunStatus：`Run succeeded` 只说明循环正常退出，和 `passed` 以及用户任务是否完成不同。Commit 68/69 再进一步进行任务级结果验证。无需 Chain/Parallel/Router：工具与 LLM 之间的反馈由 ReAct 驱动，权限和执行预算已由 Harness 管理。

## 测试与验收

实际环境 Go 1.23.2，仓库 go.mod 要求 1.27.4；未更改项目依赖或版本。独立核心使用真实 Unix 进程和真实 Go 工具链验证：

```bash
GOTOOLCHAIN=local GO111MODULE=off go test -race -v \
  components/tool/builtin/command_process.go \
  components/tool/builtin/filesystem_errors.go \
  components/tool/builtin/command_process_test.go
```

7 个顶层测试和 5 个子测试 PASS（`ok command-line-arguments 3.932s`）：白名单、输出上限、环境过滤、正常/非零退出、实际工作目录、UTF-8、子进程取消、启动失败、真实 Go 测试失败及通过。测试代码使用可信的固定 Shell 脚本构造子进程场景；生产 RunCommand 不启动 Shell。真实 Go fixture 是独立无依赖模块，Go 1.23 可编译，不等于 Hino 整体可编译。

`go test ./...` 实际尝试下载 Go 1.27.4 时 DNS connection refused，未进入编译。GenericTool/Executor 的权限用例和 CLI Mock Model 的可见性、非零结果反馈测试已编写，尚待匹配工具链验证。

本地：

```bash
go test ./components/tool/builtin ./internal/cli
go test ./...
go test -race ./...
go vet ./...
go build -o bin/hino ./cmd/hino
```

仅在自己创建的可信临时工作区体验：先在临时目录准备 go.mod 与 Go 源码、单元测试，再使用 `--workspace "$workspace" --enable-go-test --permission-mode approval --timeout 10m` 让 Agent 执行测试并修复明确的失败。不要将未审查项目的测试代码自动执行。执行的测试结果以工具返回值和独立验证为准。

## 总结

命令调用白名单约束的是调用入口，无法约束被执行代码。正常非零退出属于可用观察结果，未知副作用必须保守处理。利用现有 Harness，最小工具扩展就能完成验证反馈循环，而无需额外 Agent 调度架构。
