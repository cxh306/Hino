// Package mcp implements a deliberately limited MCP 2025-11-25 HTTP client.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const (
	ProtocolVersion  = "2025-11-25"
	maxResponseBytes = 1 << 20
	maxToolPages     = 16
	maxTools         = 256
)

var ErrUnsupported = errors.New("unsupported MCP server feature")

// Client is ready for requests after Connect. IDs are safe across goroutines.
// This teaching client supports stateless local HTTP servers returning JSON.
type Client struct {
	endpoint string
	http     *http.Client
	nextID   atomic.Uint64
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      uint64 `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string { return fmt.Sprintf("MCP JSON-RPC error %d: %s", e.Code, e.Message) }

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      uint64          `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error"`
}

// ValidateEndpoint accepts only explicitly configured literal loopback HTTP URLs.
func ValidateEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path == "" || u.Opaque != "" {
		return errors.New("MCP endpoint must be a local HTTP URL with an explicit path")
	}
	ip := net.ParseIP(u.Hostname())
	if ip == nil || !ip.IsLoopback() || u.Port() == "" {
		return errors.New("MCP endpoint must use a literal loopback IP and explicit port")
	}
	return nil
}

func Connect(ctx context.Context, endpoint string) (*Client, error) {
	if err := ValidateEndpoint(endpoint); err != nil {
		return nil, err
	}
	// Do not use environment proxies or follow redirects to other hosts.
	transport := &http.Transport{Proxy: nil, IdleConnTimeout: 30 * time.Second}
	c := &Client{endpoint: endpoint, http: &http.Client{Transport: transport, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	ready := false
	defer func() {
		if !ready {
			transport.CloseIdleConnections()
		}
	}()
	var result struct {
		ProtocolVersion string                     `json:"protocolVersion"`
		Capabilities    map[string]json.RawMessage `json:"capabilities"`
	}
	err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": ProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "hino", "version": "0.4.0-dev"},
	}, &result)
	if err != nil {
		return nil, err
	}
	if result.ProtocolVersion != ProtocolVersion {
		return nil, fmt.Errorf("%w: protocol version %q", ErrUnsupported, result.ProtocolVersion)
	}
	if tools, ok := result.Capabilities["tools"]; !ok || len(tools) == 0 || tools[0] != '{' {
		return nil, fmt.Errorf("%w: missing tools capability", ErrUnsupported)
	}
	if err := c.notifyInitialized(ctx); err != nil {
		return nil, err
	}
	ready = true
	return c, nil
}

func (c *Client) notifyInitialized(ctx context.Context) error {
	response, err := c.post(ctx, rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		return fmt.Errorf("MCP initialized notification: HTTP %d", response.StatusCode)
	}
	return nil
}

func (c *Client) post(ctx context.Context, message rpcRequest) (*http.Response, error) {
	data, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	// The protocol requires both values; this limited implementation rejects SSE responses explicitly.
	req.Header.Set("Accept", "application/json, text/event-stream")
	if message.Method != "initialize" {
		req.Header.Set("MCP-Protocol-Version", ProtocolVersion)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if response.Header.Get("Mcp-Session-Id") != "" {
		response.Body.Close()
		return nil, fmt.Errorf("%w: stateful sessions; configure stateless HTTP", ErrUnsupported)
	}
	return response, nil
}

func (c *Client) request(ctx context.Context, method string, params any, out any) error {
	id := c.nextID.Add(1)
	response, err := c.post(ctx, rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("MCP %s: HTTP %d", method, response.StatusCode)
	}
	contentType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return fmt.Errorf("%w: expected application/json response, got %q (configure JSON responses)", ErrUnsupported, response.Header.Get("Content-Type"))
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxResponseBytes {
		return errors.New("MCP response exceeds 1 MiB")
	}
	var envelope rpcResponse
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("decode MCP response: %w", err)
	}
	if envelope.JSONRPC != "2.0" || envelope.ID != id {
		return errors.New("MCP response version or ID mismatch")
	}
	if envelope.Error != nil {
		if len(envelope.Result) > 0 {
			return errors.New("invalid MCP response: both error and result")
		}
		return envelope.Error
	}
	if len(envelope.Result) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Result), []byte("null")) {
		return errors.New("missing MCP result")
	}
	if err := json.Unmarshal(envelope.Result, out); err != nil {
		return fmt.Errorf("decode MCP %s result: %w", method, err)
	}
	return nil
}

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Execution   struct {
		TaskSupport string `json:"taskSupport"`
	} `json:"execution"`
}

func (c *Client) ListTools(ctx context.Context) ([]ToolDefinition, error) {
	var tools []ToolDefinition
	seenNames := make(map[string]bool)
	seenCursors := make(map[string]bool)
	var cursor *string
	for range maxToolPages {
		params := map[string]string{}
		if cursor != nil {
			params["cursor"] = *cursor
		}
		var page struct {
			Tools      []ToolDefinition `json:"tools"`
			NextCursor *string          `json:"nextCursor"`
		}
		if err := c.request(ctx, "tools/list", params, &page); err != nil {
			return nil, err
		}
		if page.Tools == nil {
			return nil, errors.New("MCP tools/list missing tools array")
		}
		for _, definition := range page.Tools {
			if definition.Name == "" || seenNames[definition.Name] {
				return nil, errors.New("MCP tools/list contains empty or duplicate tool name")
			}
			seenNames[definition.Name] = true
			tools = append(tools, definition)
			if len(tools) > maxTools {
				return nil, errors.New("MCP tool discovery limit exceeded")
			}
		}
		if page.NextCursor == nil {
			return tools, nil
		}
		cursor = page.NextCursor
		if seenCursors[*cursor] {
			return nil, errors.New("MCP pagination cursor repeated")
		}
		seenCursors[*cursor] = true
	}
	return nil, errors.New("MCP tool discovery page limit exceeded")
}

type CallResult struct {
	Text    string
	IsError bool
}

func (c *Client) CallTool(ctx context.Context, name string, arguments json.RawMessage) (CallResult, error) {
	if name == "" {
		return CallResult{}, errors.New("MCP tool name is required")
	}
	arguments = bytes.TrimSpace(arguments)
	if !json.Valid(arguments) || arguments[0] != '{' {
		return CallResult{}, errors.New("MCP arguments must be a JSON object")
	}
	var result struct {
		Content []struct {
			Type string  `json:"type"`
			Text *string `json:"text"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		IsError           bool            `json:"isError"`
	}
	if err := c.request(ctx, "tools/call", struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}{name, arguments}, &result); err != nil {
		return CallResult{}, err
	}
	if result.Content == nil {
		return CallResult{}, errors.New("MCP tools/call missing content array")
	}
	var text []string
	for _, block := range result.Content {
		if block.Type != "text" || block.Text == nil {
			return CallResult{}, fmt.Errorf("%w: tool content type %q", ErrUnsupported, block.Type)
		}
		text = append(text, *block.Text)
	}
	// Structured results are preferred for successful calls, avoiding duplicate textual JSON.
	if !result.IsError && len(result.StructuredContent) > 0 {
		raw := bytes.TrimSpace(result.StructuredContent)
		if raw[0] != '{' {
			return CallResult{}, fmt.Errorf("%w: structuredContent must be an object for %s", ErrUnsupported, ProtocolVersion)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return CallResult{}, err
		}
		return CallResult{Text: compact.String()}, nil
	}
	return CallResult{Text: strings.Join(text, "\n"), IsError: result.IsError}, nil
}
