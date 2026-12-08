package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type testChatRequest struct {
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Messages []struct {
		Role       string `json:"role"`
		Content    string `json:"content"`
		ToolCallID string `json:"tool_call_id"`
	} `json:"messages"`

	ResponseFormat *struct {
		Type       string `json:"type"`
		JSONSchema struct {
			Name string `json:"name"`
		} `json:"json_schema"`
	} `json:"response_format"`
}

func testCLIArgs(
	t *testing.T,
	baseURL string,
	extra ...string,
) []string {
	t.Helper()

	root := t.TempDir()

	args := []string{
		"run",
		"--provider", "openai",
		"--model", "test-model",
		"--base-url", baseURL + "/v1",
		"--config-root", root,
		"--log-root", root,
		"--timeout", "5s",
	}

	return append(args, extra...)
}

func readChatRequest(
	t *testing.T,
	w http.ResponseWriter,
	r *http.Request,
) (testChatRequest, bool) {
	t.Helper()

	var request testChatRequest

	if r.Method != http.MethodPost {
		t.Errorf("unexpected method: %s", r.Method)
	}

	if r.URL.Path != "/v1/chat/completions" {
		t.Errorf("unexpected path: %s", r.URL.Path)
	}

	if r.Header.Get("Authorization") != "Bearer test-key" {
		t.Error("missing authorization")
	}

	if err := json.NewDecoder(r.Body).
		Decode(&request); err != nil {
		t.Error(err)
		w.WriteHeader(http.StatusBadRequest)

		return request, false
	}

	return request, true
}

func writeCompletion(
	w http.ResponseWriter,
	content string,
	finishReason string,
	toolCalls []map[string]any,
) {
	message := map[string]any{
		"role":    "assistant",
		"content": content,
	}

	if len(toolCalls) > 0 {
		message["tool_calls"] = toolCalls
	}

	response := map[string]any{
		"id":     "chatcmpl_test",
		"object": "chat.completion",
		"model":  "test-model",
		"choices": []map[string]any{
			{
				"index":         0,
				"message":       message,
				"finish_reason": finishReason,
			},
		},
		"usage": map[string]int{
			"prompt_tokens":     10,
			"completion_tokens": 5,
			"total_tokens":      15,
		},
	}

	w.Header().Set(
		"Content-Type",
		"application/json",
	)

	_ = json.NewEncoder(w).Encode(response)
}

func writeStreamCompletion(
	w http.ResponseWriter,
	deltas ...string,
) {
	w.Header().Set(
		"Content-Type",
		"text/event-stream",
	)

	for _, delta := range deltas {
		chunk := map[string]any{
			"choices": []map[string]any{
				{
					"index": 0,
					"delta": map[string]string{
						"content": delta,
					},
				},
			},
		}

		data, _ := json.Marshal(chunk)

		fmt.Fprintf(w, "data: %s\n\n", data)
		w.(http.Flusher).Flush()
	}

	fmt.Fprint(w,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`+
			"\n\n",
	)

	fmt.Fprint(w,
		`data: {"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`+
			"\n\n",
	)

	fmt.Fprint(w, "data: [DONE]\n\n")

	w.(http.Flusher).Flush()
}

func assertContains(
	t *testing.T,
	got string,
	want string,
) {
	t.Helper()

	if !strings.Contains(got, want) {
		t.Fatalf(
			"output=%q, missing=%q",
			got,
			want,
		)
	}
}

func TestCLIReAct(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				request, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				if request.Stream {
					t.Error("unexpected streaming request")
				}

				if request.Model != "test-model" {
					t.Error("unexpected model")
				}

				writeCompletion(
					w,
					"Hello Agent",
					"stop",
					nil,
				)
			},
		),
	)
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Run(
		context.Background(),
		testCLIArgs(
			t,
			server.URL,
			"--mode", "react",
			"hello",
		),
		&stdout,
		&stderr,
	)
	if err != nil {
		t.Fatal(err)
	}

	if stdout.String() != "Hello Agent\n" {
		t.Fatalf(
			"unexpected stdout: %q",
			stdout.String(),
		)
	}

	assertContains(
		t,
		stderr.String(),
		"Status: succeeded",
	)

	assertContains(
		t,
		stderr.String(),
		"Model calls: 1",
	)

	assertContains(
		t,
		stderr.String(),
		"Total tokens: 15",
	)
	assertContains(t, stderr.String(), "Observed model attempts: 1 (failed=0, fallback=0)")

}

func TestCLIStreaming(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				request, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				if !request.Stream {
					t.Error("expected streaming request")
				}

				writeStreamCompletion(
					w,
					"Hello",
					" Agent",
				)
			},
		),
	)
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Run(
		context.Background(),
		testCLIArgs(
			t,
			server.URL,
			"--mode", "react",
			"--stream",
			"hello",
		),
		&stdout,
		&stderr,
	)
	if err != nil {
		t.Fatal(err)
	}

	if stdout.String() != "Hello Agent\n" {
		t.Fatalf(
			"unexpected stdout: %q",
			stdout.String(),
		)
	}

	logs := stderr.String()

	assertContains(t, logs, "[Agent] Run started")
	assertContains(t, logs, "[Model 1] react")
	assertContains(t, logs, "Hello Agent")
	assertContains(t, logs, "[Agent] Run succeeded")
	assertContains(t, logs, "Total tokens: 15")
}

func TestCLIPlanned(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	for _, stream := range []bool{false, true} {
		t.Run(
			fmt.Sprintf("stream_%t", stream),
			func(t *testing.T) {
				var calls atomic.Int32

				server := httptest.NewServer(
					http.HandlerFunc(
						func(w http.ResponseWriter, r *http.Request) {
							request, ok := readChatRequest(t, w, r)
							if !ok {
								return
							}

							switch calls.Add(1) {
							case 1:
								// Planner
								if request.Stream {
									t.Error("planner must not stream")
								}

								if request.ResponseFormat == nil ||
									request.ResponseFormat.JSONSchema.Name != "task_plan" {
									t.Error("missing plan schema")
								}

								writeCompletion(
									w,
									`{"steps":["Complete task"]}`,
									"stop",
									nil,
								)

							case 2:
								// ReAct Task
								if request.Stream != stream {
									t.Error("unexpected task stream mode")
								}

								if stream {
									writeStreamCompletion(
										w,
										"Task ",
										"completed",
									)
								} else {
									writeCompletion(
										w,
										"Task completed",
										"stop",
										nil,
									)
								}

							case 3:
								// Synthesis
								if request.Stream {
									t.Error("synthesis must not stream")
								}

								writeCompletion(
									w,
									"Final answer",
									"stop",
									nil,
								)

							case 4:
								// Verifier
								if request.Stream {
									t.Error("verifier must not stream")
								}

								if request.ResponseFormat == nil ||
									request.ResponseFormat.JSONSchema.Name != "verification" {
									t.Error("missing verification schema")
								}

								writeCompletion(
									w,
									`{"passed":true,"feedback":"Complete"}`,
									"stop",
									nil,
								)

							default:
								t.Error("unexpected model call")
								w.WriteHeader(
									http.StatusInternalServerError,
								)
							}
						},
					),
				)
				defer server.Close()

				extra := []string{
					"--mode", "planned",
				}

				if stream {
					extra = append(extra, "--stream")
				}

				extra = append(
					extra,
					"Complete the task",
				)

				var stdout bytes.Buffer
				var stderr bytes.Buffer

				err := Run(
					context.Background(),
					testCLIArgs(
						t,
						server.URL,
						extra...,
					),
					&stdout,
					&stderr,
				)
				if err != nil {
					t.Fatal(err)
				}

				if stdout.String() != "Final answer\n" {
					t.Fatalf(
						"unexpected stdout: %q",
						stdout.String(),
					)
				}

				if calls.Load() != 4 {
					t.Fatal("incorrect model call count")
				}

				logs := stderr.String()

				assertContains(
					t,
					logs,
					"Model calls: 4",
				)

				assertContains(
					t,
					logs,
					"Total tokens: 60",
				)

				if stream {
					assertContains(t, logs, "[Model 1] planning")
					assertContains(t, logs, "[Model 2] task")
					assertContains(t, logs, "[Model 3] synthesis")
					assertContains(t, logs, "[Model 4] verify")

					assertContains(t, logs, "Task completed")

					if strings.Contains(logs, "Final answer") {
						t.Fatal("candidate answer was streamed")
					}
				}
			},
		)
	}
}

func TestCLIToolExecution(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	configRoot := t.TempDir()

	err := os.WriteFile(
		filepath.Join(configRoot, "server.json"),
		[]byte(`{"port":8090}`),
		0600,
	)
	if err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				request, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				switch calls.Add(1) {
				case 1:
					// 第一次请求，模型要求读取配置。
					writeCompletion(
						w,
						"",
						"tool_calls",
						[]map[string]any{
							{
								"id":   "call_001",
								"type": "function",
								"function": map[string]string{
									"name":      "read_config",
									"arguments": `{"path":"server.json"}`,
								},
							},
						},
					)

				case 2:
					// 第二次请求必须包含真实工具结果。
					found := false

					for _, message := range request.Messages {
						if message.Role == "tool" &&
							message.ToolCallID == "call_001" &&
							strings.Contains(
								message.Content,
								"8090",
							) {
							found = true
							break
						}
					}

					if !found {
						t.Error("missing actual config result")
					}

					writeCompletion(
						w,
						"Service uses port 8090",
						"stop",
						nil,
					)

				default:
					t.Error("unexpected model call")
					w.WriteHeader(
						http.StatusInternalServerError,
					)
				}
			},
		),
	)
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err = Run(
		context.Background(),
		testCLIArgs(
			t,
			server.URL,
			"--mode", "react",
			"--config-root", configRoot,
			"Read server.json",
		),
		&stdout,
		&stderr,
	)
	if err != nil {
		t.Fatal(err)
	}

	if stdout.String() != "Service uses port 8090\n" {
		t.Fatalf(
			"unexpected stdout: %q",
			stdout.String(),
		)
	}

	if calls.Load() != 2 {
		t.Fatal("incorrect model call count")
	}

	assertContains(
		t,
		stderr.String(),
		"Model calls: 2",
	)

	assertContains(
		t,
		stderr.String(),
		"Tool calls: 1",
	)

	assertContains(
		t,
		stderr.String(),
		"Total tokens: 30",
	)
}

func TestCLIInvalidMode(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Run(
		context.Background(),
		[]string{
			"run",
			"--model", "test-model",
			"--mode", "unknown",
			"hello",
		},
		&stdout,
		&stderr,
	)

	if err == nil {
		t.Fatal("expected invalid mode error")
	}

	assertContains(
		t,
		err.Error(),
		"unsupported mode",
	)

	if stdout.Len() != 0 {
		t.Fatal("unexpected stdout")
	}
}

func TestCLIModelError(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				w.WriteHeader(
					http.StatusTooManyRequests,
				)

				fmt.Fprint(w, `{
					"error": {
						"message": "rate limit exceeded",
						"type": "rate_limit_error",
						"code": "rate_limit"
					}
				}`)
			},
		),
	)
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Run(
		context.Background(),
		testCLIArgs(
			t,
			server.URL,
			"hello",
		),
		&stdout,
		&stderr,
	)

	if err == nil {
		t.Fatal("expected model error")
	}

	if stdout.Len() != 0 {
		t.Fatal("failed run returned an answer")
	}

	assertContains(
		t,
		stderr.String(),
		"Status: failed",
	)
}

func TestCLICanceled(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	ctx, cancel := context.WithCancel(
		context.Background(),
	)
	defer cancel()

	server := httptest.NewServer(
		http.HandlerFunc(
			func(w http.ResponseWriter, r *http.Request) {
				_, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				// 模拟模型请求执行期间用户取消。
				cancel()

				select {
				case <-r.Context().Done():
				case <-time.After(3 * time.Second):
					t.Error("HTTP request was not canceled")
				}
			},
		),
	)
	defer server.Close()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	err := Run(
		ctx,
		testCLIArgs(
			t,
			server.URL,
			"--stream",
			"hello",
		),
		&stdout,
		&stderr,
	)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if stdout.Len() != 0 {
		t.Fatal("canceled run returned an answer")
	}

	assertContains(
		t,
		stderr.String(),
		"Status: canceled",
	)
}
