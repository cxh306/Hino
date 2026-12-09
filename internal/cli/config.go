package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"hino/components/mcp"
	"hino/components/tool"
	"hino/harness/artifact"
	"hino/harness/contextmgr"
)

const (
	ProviderOpenAI = "openai"
	ProviderOllama = "ollama"

	ModeReAct   = "react"
	ModePlanned = "planned"
	ModeDAG     = "dag"
)

type Config struct {
	Provider        string
	Model           string
	BaseURL         string
	APIKey          string
	ReasoningEffort string

	Mode            string
	Stream          bool
	Prompt          string
	SessionFile     string
	CheckpointFile  string
	Resume          bool
	PauseAfterTurns int

	ConfigRoot    string
	LogRoot       string
	WorkspaceRoot string
	EnableGoTest  bool
	RequireGoTest bool

	ContextWindow      int
	MaxOutputTokens    int
	MaxToolResultRunes int
	ArtifactRoot       string
	Summarization      contextmgr.SummarizationConfig
	MemoryDir          string
	MCPEndpoint        string
	MCPTools           string
	SkillsDir          string
	PermissionMode     tool.PermissionMode

	MaxModelCalls int
	MaxToolCalls  int

	Timeout time.Duration

	PhaseModels map[string]string
}

func ParseConfig(args []string) (Config, error) {
	return parseConfig(args, io.Discard)
}

func parseConfig(
	args []string,
	output io.Writer,
) (Config, error) {
	return parseConfigFor(args, output, false)
}

func parseConfigFor(args []string, output io.Writer, chat bool) (Config, error) {
	var config Config
	command := "run"
	if chat {
		command = "chat"
	}
	fs := flag.NewFlagSet(command, flag.ContinueOnError)

	fs.SetOutput(output)
	fs.StringVar(&config.ReasoningEffort, "reasoning-effort", "", "Ollama only: none to request disabled thinking; default preserves provider behavior")
	if chat {
		fs.StringVar(&config.SessionFile, "session-file", "", "save or resume dialogue in a local JSON file; empty keeps chat in memory")
	} else {
		fs.StringVar(&config.CheckpointFile, "checkpoint-file", "", "save standalone ReAct execution at complete turn boundaries")
		fs.BoolVar(&config.Resume, "resume", false, "resume a saved checkpoint instead of accepting a new prompt")
		fs.IntVar(&config.PauseAfterTurns, "pause-after-turns", 0, "pause after this many complete non-final turns in this invocation; zero runs to completion")
	}

	fs.StringVar(
		&config.Provider,
		"provider",
		ProviderOllama,
		"model provider: openai or ollama",
	)

	fs.StringVar(
		&config.Model,
		"model",
		os.Getenv("AETHER_MODEL"),
		"model name",
	)

	fs.StringVar(
		&config.BaseURL,
		"base-url",
		"",
		"model API base URL",
	)

	fs.StringVar(
		&config.Mode,
		"mode",
		ModeReAct,
		"execution mode: react, planned or dag",
	)

	fs.BoolVar(
		&config.Stream,
		"stream",
		false,
		"enable streaming",
	)

	fs.StringVar(
		&config.ConfigRoot,
		"config-root",
		".",
		"allowed config directory",
	)

	fs.StringVar(
		&config.LogRoot,
		"log-root",
		".",
		"allowed log directory",
	)

	fs.StringVar(&config.WorkspaceRoot, "workspace", "", "enable coding tools in this directory; replaces diagnostic tools")
	fs.BoolVar(&config.EnableGoTest, "enable-go-test", false, "allow executing Go tests in a trusted workspace (not sandboxed)")
	fs.BoolVar(&config.RequireGoTest, "require-go-test", false, "require observed passing Go test after last write (standalone workspace react only)")

	fs.IntVar(
		&config.ContextWindow,
		"context-window",
		8192,
		"context window size",
	)

	fs.IntVar(
		&config.MaxOutputTokens,
		"max-output-tokens",
		2048,
		"maximum model output tokens",
	)

	fs.IntVar(
		&config.MaxModelCalls,
		"max-model-calls",
		20,
		"maximum model calls per run",
	)

	fs.IntVar(
		&config.MaxToolCalls,
		"max-tool-calls",
		20,
		"maximum tool calls per run",
	)

	fs.DurationVar(
		&config.Timeout,
		"timeout",
		5*time.Minute,
		"maximum run duration",
	)

	fs.IntVar(&config.MaxToolResultRunes, "max-tool-result-runes", 0, "maximum runes per tool result; 0 disables reduction")
	fs.StringVar(&config.ArtifactRoot, "artifact-root", "", "directory for offloaded tool results; empty disables offloading")

	fs.BoolVar(&config.Summarization.Enabled, "summarize", false, "enable rolling context summarization")
	fs.Float64Var(&config.Summarization.TriggerRatio, "summary-trigger-ratio", 0.75, "fraction of input budget that triggers summarization")
	fs.IntVar(&config.Summarization.KeepRecent, "summary-keep-recent", 2, "recent complete execution units to retain")
	fs.IntVar(&config.Summarization.MaxOutputTokens, "summary-max-output-tokens", 1024, "maximum summary output tokens")

	fs.StringVar(&config.MemoryDir, "memory-dir", "", "directory for explicit cross-run memory; empty disables memory")

	fs.StringVar(&config.MCPEndpoint, "mcp-endpoint", "", "local stateless MCP HTTP endpoint; empty disables MCP")
	fs.StringVar(&config.MCPTools, "mcp-tools", "", "explicit comma-separated allowlist of MCP tool names")

	fs.StringVar(&config.SkillsDir, "skills-dir", "", "trusted local skills directory; empty disables skills")

	var permissionMode string
	fs.StringVar(&permissionMode, "permission-mode", string(tool.ModeApproval), "tool authorization: readonly, approval or auto")

	var phaseModels PhaseModelFlags

	fs.Var(
		&phaseModels,
		"phase-model",
		"override model for an agent phase (phase=model)",
	)

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	config.PermissionMode = tool.PermissionMode(permissionMode)
	config.APIKey = os.Getenv("OPENAI_API_KEY")
	config.Prompt = strings.Join(fs.Args(), " ")
	config.PhaseModels = phaseModels

	if config.SessionFile != "" && strings.TrimSpace(config.SessionFile) == "" {
		return Config{}, errors.New("session file cannot be blank")
	}
	if chat && (config.Mode != ModeReAct || len(fs.Args()) != 0) {
		return Config{}, errors.New("chat supports react mode and reads prompts from stdin")
	}
	if err := config.validate(chat); err != nil {
		return Config{}, err
	}

	return config, nil
}

func (c Config) Validate() error { return c.validate(false) }

func (c Config) validate(chat bool) error {
	if c.RequireGoTest && (chat || c.WorkspaceRoot == "" || !c.EnableGoTest || c.PermissionMode == tool.ModeReadOnly || c.Mode != ModeReAct) {
		return errors.New("--require-go-test requires standalone react, --workspace, --enable-go-test and write/execute authorization")
	}
	if c.EnableGoTest && c.WorkspaceRoot == "" {
		return errors.New("--enable-go-test requires --workspace")
	}
	if c.WorkspaceRoot != "" {
		if strings.TrimSpace(c.WorkspaceRoot) == "" {
			return errors.New("workspace cannot be blank")
		}
		if c.MCPEndpoint != "" || c.MCPTools != "" {
			return errors.New("workspace mode does not yet support MCP tools")
		}
		if c.CheckpointFile != "" || c.SessionFile != "" {
			return errors.New("workspace mode does not yet support checkpoint or persistent session files")
		}
	}

	if _, err := tool.NewModePolicy(c.PermissionMode); err != nil {
		return err
	}
	if err := validateMCPConfig(c); err != nil {
		return err
	}

	if c.SkillsDir != "" && strings.TrimSpace(c.SkillsDir) == "" {
		return errors.New("skills directory cannot be blank")
	}

	if c.MemoryDir != "" && strings.TrimSpace(c.MemoryDir) == "" {
		return errors.New("memory directory cannot be blank")
	}
	if err := c.Summarization.Validate(); err != nil {
		return err
	}
	if c.MaxToolResultRunes < 0 {
		return errors.New("max tool result runes cannot be negative")
	}
	if c.ArtifactRoot != "" && (strings.TrimSpace(c.ArtifactRoot) == "" || c.MaxToolResultRunes < artifact.MinResultRunes) {
		return fmt.Errorf("artifact offloading requires a nonblank root and --max-tool-result-runes >= %d", artifact.MinResultRunes)
	}
	if strings.TrimSpace(c.Provider) == "" {
		return errors.New("provider is required")
	}

	if c.ReasoningEffort != "" && (c.Provider != ProviderOllama || c.ReasoningEffort != "none") {
		return errors.New("reasoning-effort supports only none with Ollama")
	}

	switch c.Mode {
	case ModeReAct, ModePlanned, ModeDAG:
	default:
		return fmt.Errorf(
			"unsupported mode: %s",
			c.Mode,
		)
	}

	for phase, modelName := range c.PhaseModels {
		if err := validatePhaseModel(
			phase,
			modelName,
		); err != nil {
			return err
		}
	}

	if strings.TrimSpace(c.Model) == "" {
		return errors.New("model is required")
	}

	if c.PauseAfterTurns < 0 || (c.CheckpointFile != "" && strings.TrimSpace(c.CheckpointFile) == "") {
		return errors.New("invalid checkpoint settings")
	}
	if c.CheckpointFile == "" && (c.Resume || c.PauseAfterTurns != 0) {
		return errors.New("resume and pause require --checkpoint-file")
	}
	if c.CheckpointFile != "" && (chat || c.Mode != ModeReAct || c.Stream || c.ArtifactRoot != "") {
		return errors.New("checkpoint supports standalone non-streaming react without artifact offloading")
	}
	if c.Resume && strings.TrimSpace(c.Prompt) != "" {
		return errors.New("resume uses the original goal; do not provide a prompt")
	}
	if !chat && !c.Resume && strings.TrimSpace(c.Prompt) == "" {
		return errors.New("prompt is required")
	}

	if c.Timeout <= 0 {
		return errors.New("timeout must be positive")
	}

	return nil
}

func validateMCPConfig(c Config) error {
	if c.MCPEndpoint == "" && c.MCPTools == "" {
		return nil
	}
	if c.MCPEndpoint == "" || c.MCPTools == "" {
		return errors.New("MCP requires both --mcp-endpoint and --mcp-tools")
	}
	if err := mcp.ValidateEndpoint(c.MCPEndpoint); err != nil {
		return err
	}
	_, err := mcp.ParseToolNames(c.MCPTools)
	return err
}
