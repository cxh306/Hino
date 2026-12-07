package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type testRequest struct {
	JSONRPC string                     `json:"jsonrpc"`
	ID      *uint64                    `json:"id"`
	Method  string                     `json:"method"`
	Params  map[string]json.RawMessage `json:"params"`
}

func readRequest(t *testing.T, w http.ResponseWriter, r *http.Request) (testRequest, bool) {
	t.Helper()
	var msg testRequest
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		t.Error(err)
		w.WriteHeader(400)
		return msg, false
	}
	if r.Method != http.MethodPost || r.URL.Path != "/mcp" || msg.JSONRPC != "2.0" {
		t.Errorf("bad request: %+v", msg)
	}
	if r.Header.Get("Accept") != "application/json, text/event-stream" || r.Header.Get("Content-Type") != "application/json" {
		t.Error("missing content negotiation")
	}
	if msg.Method != "initialize" && r.Header.Get("MCP-Protocol-Version") != ProtocolVersion {
		t.Error("missing protocol version")
	}
	return msg, true
}
func respond(w http.ResponseWriter, id *uint64, result any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}
func readyServer(t *testing.T, handler func(http.ResponseWriter, *http.Request, testRequest)) *httptest.Server {
	t.Helper()
	var initialized atomic.Bool
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		msg, ok := readRequest(t, w, r)
		if !ok {
			return
		}
		switch msg.Method {
		case "initialize":
			if string(msg.Params["protocolVersion"]) != `"`+ProtocolVersion+`"` || msg.ID == nil {
				t.Error("bad initialize")
			}
			respond(w, msg.ID, map[string]any{"protocolVersion": ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "test", "version": "1"}})
		case "notifications/initialized":
			if msg.ID != nil {
				t.Error("notification has id")
			}
			initialized.Store(true)
			w.WriteHeader(202)
		default:
			if !initialized.Load() {
				t.Error("request before initialized")
			}
			handler(w, r, msg)
		}
	}))
}
func TestClientDiscoveryAndCall(t *testing.T) {
	srv := readyServer(t, func(w http.ResponseWriter, r *http.Request, msg testRequest) {
		switch msg.Method {
		case "tools/list":
			name := "echo"
			page := map[string]any{}
			if cursor := string(msg.Params["cursor"]); cursor == "" {
				page["nextCursor"] = ""
			} else if cursor == `""` {
				name = "other"
			} else {
				t.Error("wrong cursor")
			}
			page["tools"] = []map[string]any{{"name": name, "inputSchema": map[string]string{"type": "object"}}}
			respond(w, msg.ID, page)
		case "tools/call":
			if string(msg.Params["name"]) != `"echo"` || string(msg.Params["arguments"]) != `{"n":9007199254740993}` {
				t.Errorf("wrong arguments: %+v", msg.Params)
			}
			respond(w, msg.ID, map[string]any{"content": []map[string]string{{"type": "text", "text": "hello"}, {"type": "text", "text": "世界"}}})
		default:
			t.Error("unexpected method")
			w.WriteHeader(400)
		}
	})
	defer srv.Close()
	c, err := Connect(context.Background(), srv.URL+"/mcp")
	if err != nil {
		t.Fatal(err)
	}
	defs, err := c.ListTools(context.Background())
	if err != nil || len(defs) != 2 || defs[1].Name != "other" {
		t.Fatalf("%+v %v", defs, err)
	}
	result, err := c.CallTool(context.Background(), "echo", json.RawMessage(`{"n":9007199254740993}`))
	if err != nil || result.Text != "hello\n世界" || result.IsError {
		t.Fatalf("%+v %v", result, err)
	}
}
func TestClientStructuredAndToolErrors(t *testing.T) {
	srv := readyServer(t, func(w http.ResponseWriter, r *http.Request, msg testRequest) {
		switch string(msg.Params["name"]) {
		case `"structured"`:
			respond(w, msg.ID, map[string]any{"content": []any{}, "structuredContent": map[string]int{"port": 8080}})
		case `"failed"`:
			respond(w, msg.ID, map[string]any{"content": []map[string]string{{"type": "text", "text": "not found"}}, "isError": true})
		case `"rpc"`:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": msg.ID, "error": map[string]any{"code": -32602, "message": "invalid params"}})
		default:
			respond(w, msg.ID, map[string]any{"content": []map[string]string{{"type": "image", "data": "AA=="}}})
		}
	})
	defer srv.Close()
	c, err := Connect(context.Background(), srv.URL+"/mcp")
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.CallTool(context.Background(), "structured", json.RawMessage(`{}`))
	if err != nil || a.Text != `{"port":8080}` {
		t.Fatal(a, err)
	}
	a, err = c.CallTool(context.Background(), "failed", json.RawMessage(`{}`))
	if err != nil || !a.IsError || a.Text != "not found" {
		t.Fatal(a, err)
	}
	_, err = c.CallTool(context.Background(), "rpc", json.RawMessage(`{}`))
	var rpc *RPCError
	if !errors.As(err, &rpc) || rpc.Code != -32602 {
		t.Fatal(err)
	}
	_, err = c.CallTool(context.Background(), "image", json.RawMessage(`{}`))
	if !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	_, err = c.CallTool(context.Background(), "failed", json.RawMessage(`[]`))
	if err == nil {
		t.Fatal("accepted non-object arguments")
	}
}
func TestClientRejectsProtocolAndTransport(t *testing.T) {
	for _, mode := range []string{"version", "session", "sse", "id", "redirect", "large"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				msg, ok := readRequest(t, w, r)
				if !ok {
					return
				}
				switch mode {
				case "version":
					respond(w, msg.ID, map[string]any{"protocolVersion": "2024-11-05"})
				case "session":
					w.Header().Set("Mcp-Session-Id", "session-1")
					respond(w, msg.ID, map[string]any{})
				case "sse":
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintln(w, "data: {}")
				case "id":
					n := *msg.ID + 1
					respond(w, &n, map[string]any{})
				case "redirect":
					http.Redirect(w, r, "http://example.com/", http.StatusTemporaryRedirect)
				case "large":
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, strings.Repeat(" ", maxResponseBytes+1))
				}
			}))
			defer srv.Close()
			if _, err := Connect(context.Background(), srv.URL+"/mcp"); err == nil {
				t.Fatal("accepted invalid transport")
			}
		})
	}
}
func TestClientPaginationCycle(t *testing.T) {
	srv := readyServer(t, func(w http.ResponseWriter, r *http.Request, msg testRequest) {
		respond(w, msg.ID, map[string]any{"tools": []any{}, "nextCursor": "same"})
	})
	defer srv.Close()
	c, err := Connect(context.Background(), srv.URL+"/mcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListTools(context.Background()); err == nil {
		t.Fatal("accepted cursor loop")
	}
}
func TestClientConcurrentIDsAndCancellation(t *testing.T) {
	var mu sync.Mutex
	ids := map[uint64]bool{}
	entered := make(chan struct{})
	srv := readyServer(t, func(w http.ResponseWriter, r *http.Request, msg testRequest) {
		mu.Lock()
		if ids[*msg.ID] {
			t.Error("duplicate ID")
		}
		ids[*msg.ID] = true
		mu.Unlock()
		if string(msg.Params["name"]) == `"slow"` {
			close(entered)
			<-r.Context().Done()
			return
		}
		respond(w, msg.ID, map[string]any{"content": []map[string]string{{"type": "text", "text": "ok"}}})
	})
	defer srv.Close()
	c, err := Connect(context.Background(), srv.URL+"/mcp")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.CallTool(context.Background(), "echo", json.RawMessage(`{}`))
			if err != nil || res.Text != "ok" {
				t.Error(res, err)
			}
		}()
	}
	wg.Wait()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := c.CallTool(ctx, "slow", json.RawMessage(`{}`)); done <- err }()
	select {
	case <-entered:
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("request did not reach server")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request did not cancel")
	}
}
func TestEndpointAndAllowlist(t *testing.T) {
	for _, endpoint := range []string{"https://127.0.0.1:1/mcp", "http://example.com:80/mcp", "http://localhost:80/mcp", "http://127.0.0.1/mcp", "http://user@127.0.0.1:80/mcp", "http://127.0.0.1:80/mcp?a=1"} {
		if ValidateEndpoint(endpoint) == nil {
			t.Errorf("accepted %q", endpoint)
		}
	}
	if ValidateEndpoint("http://127.0.0.1:8765/mcp") != nil || ValidateEndpoint("http://[::1]:8765/mcp") != nil {
		t.Fatal("rejected loopback")
	}
	for _, raw := range []string{"", "echo,echo", "echo,", "a.b", "bad name", strings.Repeat("a", 61)} {
		if _, err := ParseToolNames(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	if names, err := ParseToolNames("echo, port"); err != nil || len(names) != 2 || names[1] != "port" {
		t.Fatal(names, err)
	}
}
