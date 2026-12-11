package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	modelSchema "github.com/eino-contrib/jsonschema"
	validator "github.com/santhosh-tekuri/jsonschema/v6"

	"hino/components/structured"
	"hino/schema"
)

var toolNamePattern = regexp.MustCompile(
	`^[a-zA-Z0-9_-]{1,64}$`,
)

type Handler[I, O any] func(
	ctx context.Context,
	input I,
) (O, error)

type Config struct {
	Name         string
	Description  string
	ParallelSafe bool
}

type GenericTool[I, O any] struct {
	info     schema.ToolInfo
	compiled *validator.Schema
	handler  Handler[I, O]
}

// 编译期检查 GenericTool 是否实现 Tool 接口。
var _ InvokableTool = (*GenericTool[struct{}, struct{}])(nil)

func NewGenericTool[I, O any](
	registry *structured.SchemaRegistry,
	config Config,
	handler Handler[I, O],
) (*GenericTool[I, O], error) {

	if registry == nil {
		return nil, fmt.Errorf(
			"%w: schema registry is required",
			ErrInvalidConfig,
		)
	}

	if handler == nil {
		return nil, fmt.Errorf(
			"%w: handler is required",
			ErrInvalidConfig,
		)
	}

	if !toolNamePattern.MatchString(config.Name) {
		return nil, fmt.Errorf(
			"%w: invalid tool name %q",
			ErrInvalidConfig,
			config.Name,
		)
	}

	if strings.TrimSpace(config.Description) == "" {
		return nil, fmt.Errorf(
			"%w: description is required",
			ErrInvalidConfig,
		)
	}

	// 生成并获取已编译的输入参数 Schema。
	raw, compiled, err := structured.GetSchema[I](registry)
	if err != nil {
		return nil, fmt.Errorf(
			"get input schema for tool %q: %w",
			config.Name,
			err,
		)
	}

	// Function Calling 的工具参数必须是 JSON Object。
	var root struct {
		Type string `json:"type"`
	}

	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf(
			"%w: invalid input schema: %w",
			ErrInvalidConfig,
			err,
		)
	}

	if root.Type != "object" {
		return nil, fmt.Errorf(
			"%w: tool input schema must be an object",
			ErrInvalidConfig,
		)
	}

	var definition modelSchema.Schema
	if err := json.Unmarshal(raw, &definition); err != nil {
		return nil, fmt.Errorf("decode tool schema: %w", err)
	}
	return &GenericTool[I, O]{
		info: schema.ToolInfo{
			Name:         config.Name,
			Desc:         config.Description,
			ParamsOneOf:  schema.NewParamsOneOfByJSONSchema(&definition),
			ParallelSafe: config.ParallelSafe,
		},
		compiled: compiled,
		handler:  handler,
	}, nil
}

func (t *GenericTool[I, O]) Info(
	ctx context.Context,
) (*schema.ToolInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	info := t.info.Clone()

	return &info, nil
}

func (t *GenericTool[I, O]) InvokableRun(
	ctx context.Context,
	argumentsInJSON string,
	opts ...Option,
) (string, error) {

	// 1. 检查 Context。
	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 2. 解析并校验输入参数。
	input, err := structured.ParseOutput[I](
		argumentsInJSON,
		t.compiled,
	)
	if err != nil {
		return "", fmt.Errorf(
			"%w: tool %q: %w",
			ErrInvalidArguments,
			t.info.Name,
			err,
		)
	}

	// 3. 防止参数解析期间任务已被取消。
	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 4. 执行业务 Handler。
	output, err := t.handler(ctx, input)
	if err != nil {
		return "", fmt.Errorf(
			"%w: tool %q: %w",
			ErrToolExecution,
			t.info.Name,
			err,
		)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	// 5. 将业务结果序列化为 JSON。
	raw, err := json.Marshal(output)
	if err != nil {
		return "", fmt.Errorf(
			"%w: tool %q: %w",
			ErrOutputEncode,
			t.info.Name,
			err,
		)
	}

	return string(raw), nil
}
