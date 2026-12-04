# AetherAgent

A lightweight Agent Framework & Harness written in Go.

## Features

### Model Abstraction

- Unified ChatModel and StreamingChatModel interfaces
- OpenAI and Ollama model adapters
- Provider Registry and Model Factory
- Phase-based Model Routing
- Structured output and token usage tracking

### Tool System

- Strongly typed generic tools
- Automatic JSON Schema generation
- Schema compilation cache
- Tool Registry and Executor
- Concurrent tool execution
- Structured error feedback

### Agent Framework

- Generic Runnable abstraction
- Model, Tool and Agent adapters
- Chain, Parallel and Router composition
- Function-based middleware
- Timing and timeout middleware
- Lifecycle callbacks
- Retry and Fallback

### Agent Harness

- ReAct execution loop
- Plan-and-Execute
- Verification and bounded replanning
- Run and Step lifecycle management
- Execution budget enforcement
- Context window management
- Streaming event system
- Per-attempt model execution governance

## Architecture

```text
Application
    |
    v
Harness
    |
    v
Framework
    |
    v
Components
    |
    v
Schema
```

Framework provides reusable execution primitives.

Harness governs execution state, budgets, lifecycle,
context management and agent decision-making.

## Project Structure

```text
.
├── cmd/
├── schema/
├── components/
│   ├── model/
│   ├── structured/
│   └── tool/
├── framework/
│   ├── runnable/
│   ├── adapter/
│   ├── compose/
│   ├── middleware/
│   └── callback/
├── harness/
│   ├── token/
│   ├── contextmgr/
│   └── runtime/
├── internal/
│   └── cli/
├── testdata/
└── docs/
```

## Quick Start

### ReAct

```bash
./bin/hino run \
  --provider ollama \
  --model qwen3:8b \
  --mode react \
  --stream \
  "检查8080端口是否被占用"
```

### Multi-model Planned Execution

```bash
./bin/hino run \
  --provider ollama \
  --model qwen3:8b \
  --phase-model planning=qwen3:14b \
  --phase-model verify=qwen3:14b \
  --phase-model replan=qwen3:14b \
  --mode planned \
  --stream \
  --config-root ./testdata/configs \
  --log-root ./testdata/logs \
  --context-window 16384 \
  --max-output-tokens 2048 \
  --max-model-calls 30 \
  --max-tool-calls 20 \
  --timeout 10m \
  "分析服务启动失败的原因"
```

## Development

```bash
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
```

## Documentation

- [Architecture](docs/architecture.md)
- [Design Decisions](docs/design-decisions.md)
- [Evaluation](docs/evaluation.md)
- [Limitations](docs/limitations.md)

## Roadmap

- [x] V0.1 Agent Runtime
- [x] V0.2 Composable Agent Framework
- [ ] V0.3 Graph Engine
- [ ] V0.4 Advanced Harness
- [ ] V0.5 Production Runtime
- [ ] V1.0 Coding Agent