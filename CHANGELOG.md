# Changelog

## [0.2.0]

### Added

- Generic Runnable execution abstraction.
- Model and Tool component adapters.
- Agent component adapter.
- Sequential component composition.
- Concurrent component composition.
- Conditional component routing.
- Function-based middleware.
- Timing and timeout middleware.
- Component lifecycle callbacks.
- Retry and Fallback middleware.
- Model Provider Registry.
- Model Factory.
- Phase-based Model Routing.
- Runtime model execution policies.
- Per-attempt model budget enforcement.
- Model execution failure events.
- CLI phase model configuration.

### Changed

- Refactored CLI model initialization.
- Integrated framework policies into Agent Runtime.
- Moved model budget checks to per-attempt execution.
- Separated model attempts from logical execution steps.
- Extended model lifecycle events.
- Aggregated known token usage across model attempts.

### Limitations

- No Graph Engine or DAG scheduler.
- No transparent retry for streaming calls.
- Shared context budget across models.
- No cross-agent global execution budget.
- No session persistence.
- No checkpoint recovery.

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