# AetherAgent

A lightweight Agent Framework & Harness written in Go.

AetherAgent 是一个基于 Go 自主实现的 Agent Framework
与 Agent Harness，旨在探索如何将大模型的不确定性推理
转化为相对可控、可观测、可扩展的 Agent 执行过程。

当前版本：V0.1.0

## Features

### Model Layer

- 统一 ChatModel 接口
- OpenAI 与 Ollama 模型协议适配
- Tool Calling
- Structured Output
- SSE 流式响应
- Delta Aggregator

### Tool System

- 基于 Go Generics 的 GenericTool
- JSON Schema 自动生成与参数校验
- SchemaRegistry 缓存
- Tool Registry
- 工具受控并发执行
- 工具超时控制与 Panic Recovery
- 工具错误反馈与模型自我纠错

### Agent Runtime

- ReAct Agent
- Plan-and-Execute Agent
- Task Planning
- Task Execution
- Result Synthesis
- Result Verification
- Replanning
- RunState
- RunBudget

### Context Engineering

- Token Estimation
- Context Budget
- 历史消息裁剪
- 输出 Token 预算管理

### Streaming & Event System

- BaseChatModel（Generate / Stream + StreamReader）
- Agent Event Stream
- 模型执行阶段标识
- 工具执行事件
- 有界 Channel 与背压控制
- Context 取消与生命周期管理

## Architecture

```mermaid
flowchart TD
    CLI[CLI Application] --> Runtime[Agent Runtime]

    Runtime --> ReAct[ReAct]
    Runtime --> Planning[Plan-and-Execute]

    Planning --> Planner
    Planning --> Executor
    Planning --> Synthesis
    Planning --> Verifier
    Verifier -->|Failed| Planner

    ReAct --> Turn[Shared Execution Runtime]
    Planner --> Turn
    Executor --> Turn
    Synthesis --> Turn
    Verifier --> Turn

    Turn --> ContextManager
    Turn --> RunBudget
    Turn --> EventSystem
    Turn --> ChatModel
    Turn --> ToolExecutor

    ToolExecutor --> ToolRegistry
    ToolRegistry --> GenericTool
    GenericTool --> SchemaRegistry

    ChatModel --> OpenAI
    ChatModel --> Ollama
```

更多架构设计见：

- [Architecture](docs/architecture.md)
- [Design Decisions](docs/design-decisions.md)
- [Evaluation](docs/evaluation.md)
- [Known Limitations](docs/limitations.md)

## Project Structure

```text
hino/
├── cmd/                 # CLI Entry
├── internal/cli/        # Application Layer
├── schema/              # Unified Protocol
├── components/
│   ├── model/           # Model Adapters
│   ├── structured/      # Structured Output
│   └── tool/            # Tool System
├── harness/
│   ├── token/           # Token Estimation
│   ├── contextmgr/      # Context Engineering
│   └── runtime/         # Agent Runtime
├── testdata/
└── docs/
```

## Quick Start

### Requirements

- Go 1.24+
- Ollama 或 OpenAI-compatible API
- macOS/Linux 环境下可用的 lsof 命令

具体 Go 版本以 go.mod 为准。

### Build

```bash
go mod download

mkdir -p bin

go build -o bin/hino ./cmd/hino
```

### Ollama

```bash
ollama pull qwen3:8b
```

### ReAct Agent

```bash
./bin/hino run \
    --provider ollama \
    --model qwen3:8b \
    --mode react \
    "检查8090端口是否被占用"
```

### Streaming

```bash
./bin/hino run \
    --provider ollama \
    --model qwen3:8b \
    --mode react \
    --stream \
    "检查8090端口是否被占用"
```

### Plan-and-Execute Agent

```bash
./bin/hino run \
    --provider ollama \
    --model qwen3:8b \
    --mode planned \
    --stream \
    --config-root ./testdata/configs \
    --log-root ./testdata/logs \
    --context-window 16384 \
    --max-output-tokens 2048 \
    --max-model-calls 30 \
    --max-tool-calls 20 \
    --timeout 10m \
    "读取server.json和server.log，检查配置中的端口是否被占用，分析服务启动失败的原因"
```

### OpenAI

通过环境变量安全地设置 OPENAI_API_KEY，
不要将密钥写入源码或提交到 Git。

```bash
./bin/hino run \
    --provider openai \
    --model YOUR_MODEL \
    --mode react \
    "检查8090端口是否被占用"
```

## Built-in Tools

| Tool | Description |
|---|---|
| query_port | 查询端口监听状态及进程信息 |
| read_config | 读取指定目录中的配置文件 |
| read_log | 读取指定目录中的日志文件 |

建议将 config-root 和 log-root 设置为专用目录，
避免将敏感文件内容发送给外部模型。

## Configuration

| Option | Default |
|---|---|
| provider | ollama |
| model | AETHER_MODEL |
| mode | react |
| stream | false |
| context-window | 8192 |
| max-output-tokens | 2048 |
| max-model-calls | 20 |
| max-tool-calls | 20 |
| timeout | 5m |

## Evaluation

在 Qwen3:8B 服务诊断任务的三次真实运行中，
观测到了以下变化：

| Metric | Initial Run | Optimized Run |
|---|---:|---:|
| Model Calls | 12 | 9 |
| Tool Calls | 5 | 3 |
| Total Tokens | 24547 | 11202 |
| Duration | 144.56s | 76.92s |

累计 Token 消耗下降约 54.4%，执行耗时下降约 46.8%。

以上为探索性实验结果，并非标准化 Benchmark。
不能将全部改善归因于单一优化措施。

详情见 docs/evaluation.md。

## Testing

```bash
go test ./...

go test -race ./...

go vet ./...
```

## Roadmap

- [x] V0.1 - Mini Agent
- [ ] V0.2 - Agent Framework
- [ ] V0.3 - Graph Engine
- [ ] V0.4 - Agent Harness
- [ ] V0.5 - Production Runtime
- [ ] V1.0 - Coding Agent