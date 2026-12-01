package structured

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"hino/components/model"
	"hino/schema"
)

var ErrInvalidModelResponse = errors.New(
	"invalid structured model response",
)

type Config struct {
	MaxRepairs      int
	MaxOutputTokens int
	Temperature     float64
}

type Generator struct {
	model    model.ChatModel
	registry *SchemaRegistry
	config   Config
}

func NewGenerator(
	chatModel model.ChatModel,
	registry *SchemaRegistry,
	config Config,
) (*Generator, error) {

	if chatModel == nil {
		return nil, errors.New("chat model is required")
	}

	if registry == nil {
		return nil, errors.New("schema registry is required")
	}

	if config.MaxRepairs < 0 {
		return nil, errors.New("max repairs cannot be negative")
	}

	if config.MaxOutputTokens < 0 {
		return nil, errors.New("max output tokens cannot be negative")
	}

	if config.MaxOutputTokens == 0 {
		config.MaxOutputTokens = 1024
	}

	if math.IsNaN(config.Temperature) ||
		math.IsInf(config.Temperature, 0) ||
		config.Temperature < 0 ||
		config.Temperature > 2 {
		return nil, errors.New("temperature must be between 0 and 2")
	}

	return &Generator{
		model:    chatModel,
		registry: registry,
		config:   config,
	}, nil
}

func Generate[T any](
	ctx context.Context,
	generator *Generator,
	prompt string,
) (T, error) {

	var zero T

	if generator == nil {
		return zero, errors.New("generator is required")
	}

	if strings.TrimSpace(prompt) == "" {
		return zero, errors.New("prompt cannot be empty")
	}

	if err := ctx.Err(); err != nil {
		return zero, err
	}

	// 1. 获取 JSON Schema 和已编译的校验器。
	raw, compiled, err := GetSchema[T](generator.registry)
	if err != nil {
		return zero, err
	}

	// 2. 构造初始模型请求。
	request := schema.GenerateRequest{
		History: []schema.Message{
			schema.SystemMessage(buildSystemPrompt(string(raw))),
			schema.UserMessage(prompt),
		},
		MaxOutputTokens: generator.config.MaxOutputTokens,
		Temperature:     generator.config.Temperature,
	}

	remainingRepairs := generator.config.MaxRepairs

	for {
		// 3. 检查任务是否已取消。
		if err := ctx.Err(); err != nil {
			return zero, err
		}

		// 4. 调用模型。
		response, err := generator.model.Generate(ctx, request)

		if ctxErr := ctx.Err(); ctxErr != nil {
			return zero, ctxErr
		}

		if err != nil {
			return zero, fmt.Errorf("generate structured output: %w", err)
		}

		// 5. 检查模型响应协议。
		if err := validateResponse(response); err != nil {
			return zero, err
		}

		// 6. 解析并校验模型输出。
		result, err := ParseOutput[T](
			response.Message.Content,
			compiled,
		)
		if err == nil {
			return result, nil
		}

		// 7. 判断错误是否可以通过模型修复。
		feedback := BuildRepairFeedback(err)

		if feedback == "" {
			return zero, err
		}

		// 8. 检查剩余纠错次数。
		if remainingRepairs == 0 {
			return zero, fmt.Errorf(
				"%w: %w",
				ErrRepairExhausted,
				err,
			)
		}

		remainingRepairs--

		// 9. 将原始错误输出及纠错反馈加入历史。
		request.History = append(
			request.History,
			schema.AssistantMessage(response.Message.Content),
			schema.UserMessage(feedback),
		)
	}
}

func buildSystemPrompt(rawSchema string) string {
	return `You are a structured output generator.

Return exactly one valid JSON value.
Do not include markdown or explanations.
The output must conform to the following JSON Schema:

` + rawSchema
}

func validateResponse(response *schema.GenerateResponse) error {
	if response == nil {
		return fmt.Errorf(
			"%w: response is nil",
			ErrInvalidModelResponse,
		)
	}

	if response.FinishReason != schema.FinishStop {
		return fmt.Errorf(
			"%w: unexpected finish reason %q",
			ErrInvalidModelResponse,
			response.FinishReason,
		)
	}

	if response.Message.Role != schema.RoleAssistant {
		return fmt.Errorf(
			"%w: unexpected message role %q",
			ErrInvalidModelResponse,
			response.Message.Role,
		)
	}

	if len(response.Message.ToolCalls) > 0 {
		return fmt.Errorf(
			"%w: unexpected tool calls",
			ErrInvalidModelResponse,
		)
	}

	return nil
}
