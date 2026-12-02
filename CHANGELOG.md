# Changelog

## [0.1.0]

### Added

#### Model

- Unified ChatModel interface.
- OpenAI model adapter.
- Ollama model adapter.
- StreamingChatModel interface.
- SSE parser.
- Delta aggregator.
- Token usage normalization.

#### Structured Output

- JSON Schema generation.
- Schema compilation and caching.
- Structured output parsing.
- Output validation.

#### Tool System

- GenericTool.
- ToolRegistry.
- ToolExecutor.
- Parallel-safe tool execution.
- Tool timeout and cancellation.
- Panic recovery.
- Built-in diagnostic tools.

#### Context Engineering

- Token estimator.
- Context budget.
- Turn-based history reduction.

#### Agent Runtime

- RunState.
- RunBudget.
- ReAct Agent.
- Plan-and-Execute Agent.
- Result synthesis.
- Result verification.
- Limited replanning.

#### Streaming

- Agent Event System.
- Model phase events.
- Tool batch events.
- Streaming Runtime.
- Bounded event channels.
- Context-aware cancellation.

#### Application

- CLI configuration.
- Dependency bootstrap.
- OpenAI and Ollama selection.
- ReAct and Planning execution modes.
- Streaming event renderer.
- HTTP-based E2E test cases.

### Known Limitations

- Single model architecture.
- Sequential task execution.
- Shared task context.
- Approximate token counting.
- Limited verification reliability.
- No persistent session.
- No checkpoint recovery.
- Limited observability and evaluation.