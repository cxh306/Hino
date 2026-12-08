# Hino (AetherAgent)

A lightweight Agent Framework & Harness written in Go. V0.5.0 release candidate (requires course commits 55–61); see [release acceptance](docs/development/v0.5/62-v0.5-release.md) for verification status.

## Features

- Unified ChatModel / StreamingChatModel, OpenAI and Ollama adapters, provider factory, phase-based routing and structured output.
- Generic tools, JSON Schema generation and caching, registry, executor, concurrency control and error feedback.
- Runnable, Chain, Parallel, Router, middleware, callbacks, retry/fallback; these are reusable framework primitives, not mandatory paths for the Agent Runtime.
- Graph compilation, DAG scheduling, conditional edges and failure policies; ReAct, Plan-and-Execute and DAG Agent with shared budgets and isolated task history.
- Tool result reduction, local artifact offloading and paged reads, rolling context summarization, explicit cross-run memory.
- Local stateless MCP HTTP tool discovery/invocation, local skill discovery and model-driven activation.
- Capability-based tool permissions (`readonly`, `approval`, `auto`) and per-call human approval.
- Execution budgets, context preparation, cancellation, model attempt governance and streaming lifecycle events.

- In-memory ReAct sessions, optional local JSON dialogue persistence, and standalone non-streaming ReAct checkpoint recovery at complete iteration boundaries.
- Per-attempt model and tool-batch observations, deterministic evaluation, conservative tool retry safety, and SDK-side token cost estimates.

The V0.5 entries describe the intended integrated course changes; the full Commit 61 source and regression results have not been verified in the release preparation environment.

## Architecture

```text
Application / CLI
    |
    v
Harness: runtime, contextmgr, token, artifact, memory, skill, evaluation
    |
    +--> Framework: runnable, adapter, compose, graph, middleware, callback
    +--> Components: model, tool, structured, mcp
                  |
                  v
                Schema
```

The diagram is logical, not a mandatory call chain. See [Architecture](docs/architecture.md).

## Quick Start

Requires the Go toolchain declared in `go.mod`, a configured model provider, and `lsof` on supported local systems for live port diagnostics. With Ollama running and the selected model installed:

```bash
go build -o bin/hino ./cmd/hino
./bin/hino run --provider ollama --model qwen3:8b \
  --mode react --permission-mode readonly \
  --config-root ./testdata/configs --log-root ./testdata/logs \
  "读取 server.json 和 server.log，检查当前端口监听状态"
```

### Advanced Harness / DAG

```bash
./bin/hino run --provider ollama --model qwen3:8b \
  --mode dag --stream --permission-mode readonly \
  --config-root ./testdata/configs --log-root ./testdata/logs \
  --context-window 16384 --max-output-tokens 2048 \
  --max-model-calls 30 --max-tool-calls 20 --timeout 10m \
  --max-tool-result-runes 1024 --artifact-root .hino/artifacts \
  --summarize --summary-trigger-ratio 0.75 --summary-keep-recent 2 \
  --skills-dir examples/skills \
  "读取 server.json 和 server.log，排查服务启动失败的原因"
```

Optional features are disabled by default: result reduction, artifact offloading, summarization, memory, MCP and skills. The CLI permission mode defaults to `approval`. Skills are selected by the model; the user need not name one. The example enables features but does not guarantee that the model triggers each one. A historical bind error is not proof of current port occupancy.

### Cross-run memory

```bash
./bin/hino memory put --dir .hino/memory/demo --key server.json \
  "配置端口不等于实时占用，应重新检查监听状态"
./bin/hino memory search --dir .hino/memory/demo "读取 server.json"
./bin/hino run --model qwen3:8b --memory-dir .hino/memory/demo \
  --permission-mode readonly --config-root ./testdata/configs \
  "读取 server.json 并检查端口"
```

Memory is explicit reference data, distinct from session recovery and live evidence. Do not store credentials. MCP setup is administrator/developer configuration; see [MCP](docs/development/v0.4/49-mcp-protocol.md) and [approval](docs/development/v0.4/52-human-in-the-loop.md). The client supports only the documented local stateless HTTP JSON subset. Approval is not an OS sandbox.

### Multi-turn chat and evaluation (V0.5)

After applying commits 55–61 and building the project:

```bash
./bin/hino chat --provider ollama --model qwen3:8b \
  --permission-mode readonly --session-file .hino/sessions/demo.json
# /exit, then run the same command to continue the dialogue.
./bin/hino eval --provider ollama --model qwen3:8b \
  --mode react --repeat 3 > react-report.json
```

Session files save successful dialogue, not in-progress RunState. Checkpoints are a separate standalone ReAct feature; see the [V0.5 release checklist](docs/development/v0.5/62-v0.5-release.md). Local dialogue and checkpoint files can contain sensitive data. Evaluation uses three synthetic tasks, not a general-purpose benchmark. Cost estimation uses SDK-supplied rates, not current provider invoices.

## Development and release verification

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

See [Evaluation](docs/evaluation.md) for acceptance criteria and recorded limitations. Do not infer real task success from `RunSucceeded` or model verification alone.

## Documentation

- [Architecture](docs/architecture.md)
- [Design Decisions](docs/design-decisions.md)
- [Evaluation](docs/evaluation.md)
- [Limitations](docs/limitations.md)
- [V0.4 development index](docs/development/v0.4/README.md)
- [V0.5 development index](docs/development/v0.5/README.md)
- [Resume notes](docs/resume.md)

## Roadmap

- [x] V0.1 Agent Runtime (implementation)
- [x] V0.2 Composable Agent Framework (implementation)
- [x] V0.3 Graph Engine (implementation)
- [x] V0.4 Advanced Harness (implementation; release acceptance pending)
- [ ] V0.5 Production Runtime (course changes delivered; integrated source and release acceptance pending)
- [ ] V1.0 Coding Agent
