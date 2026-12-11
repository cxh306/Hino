package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"hino/components/model"
	"hino/schema"
)

const maxResponseBytes = 8 << 20

var ErrResponseTooLarge = errors.New("openai response too large")

type TokenLimitField string

const (
	TokenLimitCompletion TokenLimitField = "max_completion_tokens"
	TokenLimitLegacy     TokenLimitField = "max_tokens"
)

type Config struct {
	BaseURL         string
	APIKey          string
	Model           string
	Timeout         time.Duration
	TokenLimitField TokenLimitField
}

type OpenAIModel struct {
	baseURL         string
	apiKey          string
	model           string
	client          *http.Client
	tokenLimitField TokenLimitField
	tools           []*schema.ToolInfo
}

var _ model.ToolCallingChatModel = (*OpenAIModel)(nil)

func NewOpenAIModel(cfg Config) (*OpenAIModel, error) {
	switch cfg.TokenLimitField {
	case "":
		cfg.TokenLimitField = TokenLimitCompletion
	case TokenLimitCompletion, TokenLimitLegacy:
	default:
		return nil, fmt.Errorf("invalid token limit field")
	}
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("api key is required")
	}
	if strings.ContainsAny(cfg.APIKey, "\r\n") {
		return nil, fmt.Errorf("invalid api key")
	}
	if cfg.Model == "" {
		return nil, fmt.Errorf("model is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.Timeout < 0 {
		return nil, fmt.Errorf("timeout cannot be negative")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, fmt.Errorf("invalid base url")
	}
	if strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/chat/completions") {
		return nil, fmt.Errorf("base url must not include /chat/completions")
	}
	return &OpenAIModel{baseURL: strings.TrimRight(u.String(), "/"), apiKey: cfg.APIKey, model: cfg.Model, tokenLimitField: cfg.TokenLimitField, client: &http.Client{Timeout: cfg.Timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// APIError exposes the HTTP status and optional provider diagnostics.
// Error intentionally omits provider-controlled text, which may contain sensitive data.
type APIError struct {
	StatusCode int
	Type       string
	Code       string
	Message    string
}

func (e *APIError) Error() string { return fmt.Sprintf("openai API error: HTTP %d", e.StatusCode) }

func (m *OpenAIModel) apiError(status int, detail *chatError) *APIError {
	out := &APIError{StatusCode: status}
	if detail != nil {
		redact := func(s string) string { return strings.ReplaceAll(s, m.apiKey, "[REDACTED]") }
		out.Type = redact(detail.Type)
		out.Message = redact(detail.Message)
		if len(detail.Code) > 0 && string(detail.Code) != "null" {
			var code string
			if json.Unmarshal(detail.Code, &code) != nil {
				code = string(detail.Code)
			}
			out.Code = redact(code)
		}
	}
	return out
}

func (m *OpenAIModel) openPayload(ctx context.Context, payload chatRequest, stream bool) (*http.Response, error) {
	payload.Stream = stream

	if stream {
		payload.StreamOptions = &chatStreamOptions{
			IncludeUsage: true,
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		m.baseURL+"/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")

	if stream {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("openai request: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()

		data, err := readResponseBody(resp.Body)
		if err != nil {
			return nil, err
		}

		var envelope struct {
			Error *chatError `json:"error"`
		}

		_ = json.Unmarshal(data, &envelope)

		return nil, m.apiError(
			resp.StatusCode,
			envelope.Error,
		)
	}

	return resp, nil
}

func readResponseBody(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(
		io.LimitReader(reader, maxResponseBytes+1),
	)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if len(data) > maxResponseBytes {
		return nil, ErrResponseTooLarge
	}

	return data, nil
}

func (m *OpenAIModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if _, err := toChatTools(tools); err != nil {
		return nil, err
	}
	derived := *m
	derived.tools = make([]*schema.ToolInfo, len(tools))
	for i, t := range tools {
		c := t.Clone()
		derived.tools[i] = &c
	}
	return &derived, nil
}

func (m *OpenAIModel) request(input []*schema.Message, opts ...model.Option) (chatRequest, error) {
	name := m.model
	o := model.GetCommonOptions(&model.Options{Model: &name, Tools: m.tools}, opts...)
	return toChatRequest(input, o, m.tokenLimitField, model.ResolveResponseFormat(opts...))
}

func (m *OpenAIModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, err := m.request(input, opts...)
	if err != nil {
		return nil, fmt.Errorf("convert request: %w", err)
	}
	resp, err := m.openPayload(ctx, p, false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := readResponseBody(resp.Body)
	if err != nil {
		return nil, err
	}
	var wire chatResponse
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if wire.Error != nil {
		return nil, m.apiError(resp.StatusCode, wire.Error)
	}
	return fromChatResponse(wire)
}
