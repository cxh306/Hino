# Changelog

## [1.0.0] — release candidate

- Commits 63–67: Workspace, bounded source reading and literal search, exact unique edit, atomic exclusive creation and opt-in Go test execution.
- Commits 68–69: reusable Coding Profile/Service, Chain/Router, isolated deterministic evaluation with bounded Parallel batches.
- Commit 70: optional Ollama reasoning-effort `none` request, bounded diagnostic categories and tool-name trace, separate objective/process/final-fixture checks; strict pass criteria unchanged.
- Integrated source reviewed; full Go 1.27.4 regression unavailable in preparation environment. Two user-provided Qwen3 8B runs returned 0/3; no performance improvement or production-readiness claim. See `docs/development/v1.0/70-v1.0-release.md`.

## [0.5.0] — release candidate

### Intended integrated changes (commits 55–61)

- ReAct sessions and optional local JSON persistence of successful dialogue.
- Standalone non-streaming ReAct checkpoint pause/resume with budget restoration and refusal to replay in-flight operations.
- Model-attempt and tool-batch observations, including failures and DAG aggregation.
- Deterministic evaluation of synthetic configuration/log tasks with answer and tool evidence checks.
- Conservative handling of uncertain outcomes from potentially mutating tools.
- SDK-side cost estimates using supplied component rates, inclusive token usage and incomplete-coverage reporting.

### Verification / limitations

- Full Commit 61 source was unavailable during release preparation; no integrated build, regression or real-model evaluation pass is claimed.
- No arbitrary crash recovery, exactly-once external operations, distributed tracing, full billing system or complete Coding Agent toolset.
- See `docs/development/v0.5/62-v0.5-release.md` before tagging.

## [0.4.0] — release candidate

### Added

- Bounded tool result previews, local run-scoped Artifact Store and `read_artifact` pagination.
- Rolling history summaries preserving complete tool batches and known artifact references; summary calls use existing model budgets and lifecycle events.
- Explicit local cross-run memory (put/search/delete), bounded retrieval and request-only injection.
- Local stateless HTTP JSON-RPC MCP client and tool adapter; explicit discovery configuration.
- Local skill catalog and `load_skill` progressive disclosure to the model.
- Tool capability classification, permission modes and synchronous per-call human approval.

### Changed

- Synthesis and verification use bounded tool evidence; offloaded raw content remains on disk.
- Executor filters exposed tools and enforces permission before execution; run-scoped executors inherit policies.
- CLI defaults to `approval`; historical `--tool-policy` / `--allow-tools` are replaced by `--permission-mode`. SDK allowlists remain compatible.
- No standalone Guardrails module in the V0.4 baseline; existing schema, resource, permission, timeout and budget constraints remain.

### Verification / limitations

- Full project regression, real model acceptance and actual terminal approval remain pending. No measured performance improvement claimed.
- No session/checkpoint recovery, full MCP SDK, automatic memory extraction, skill script execution, or OS command sandbox.

## [0.3.0]

- Graph compilation and concurrent DAG scheduling, conditional routing and failure policy.
- Structured DAG planning, task-local history, shared model/tool budgets, event sequencing, and CLI DAG/stream output.
- A real DAG run was observed, but task completion failed despite Runtime and Verification success; see `docs/evaluation.md` for the recorded case and pending acceptance.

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
