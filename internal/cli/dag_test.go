package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"hino/harness/runtime"
)

const testDAGPlanJSON = `{
	"tasks": [
		{
			"id": "read_config",
			"goal": "Read configuration",
			"depends_on": []
		},
		{
			"id": "read_log",
			"goal": "Read logs",
			"depends_on": []
		},
		{
			"id": "diagnosis",
			"goal": "Diagnose service failure",
			"depends_on": ["read_config", "read_log"]
		}
	]
}`

type testDAGTaskPrompt struct {
	TaskID string `json:"task_id"`

	Goal string `json:"goal"`

	Dependencies map[string]runtime.DAGTaskResult `json:"dependencies"`
}

func findDAGTaskPrompt(
	request testChatRequest,
) (testDAGTaskPrompt, bool) {
	for _, message := range request.Messages {
		if message.Role != "user" {
			continue
		}

		var prompt testDAGTaskPrompt

		if err := json.Unmarshal(
			[]byte(message.Content),
			&prompt,
		); err != nil {
			continue
		}

		if prompt.TaskID != "" {
			return prompt, true
		}
	}

	return testDAGTaskPrompt{}, false
}

func TestParseConfigDAGMode(t *testing.T) {
	config, err := ParseConfig([]string{
		"--model", "test-model",
		"--mode", "dag",
		"--stream",
		"diagnose service",
	})

	if err != nil {
		t.Fatal(err)
	}

	if config.Mode != ModeDAG {
		t.Fatalf(
			"unexpected mode: %s",
			config.Mode,
		)
	}

	if !config.Stream {
		t.Fatal("expected streaming enabled")
	}

	if config.Prompt != "diagnose service" {
		t.Fatal("incorrect prompt")
	}
}

func TestCLIDAG(t *testing.T) {
	for _, tt := range []struct {
		name   string
		stream bool
	}{
		{
			name:   "non-streaming",
			stream: false,
		},
		{
			name:   "streaming",
			stream: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("OPENAI_API_KEY", "test-key")

			var modelCalls atomic.Int32
			var taskCalls atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(
					func(
						w http.ResponseWriter,
						r *http.Request,
					) {
						request, ok := readChatRequest(t, w, r)
						if !ok {
							return
						}

						modelCalls.Add(1)

						// Planning 和 Verification。
						if request.ResponseFormat != nil {
							if request.Stream {
								t.Error(
									"structured output should not stream",
								)
							}

							switch request.ResponseFormat.JSONSchema.Name {
							case "dag_plan":
								writeCompletion(
									w,
									testDAGPlanJSON,
									"stop",
									nil,
								)

							case "verification":
								writeCompletion(
									w,
									`{"passed":true,"feedback":"Complete"}`,
									"stop",
									nil,
								)

							default:
								t.Error("unexpected schema")

								w.WriteHeader(
									http.StatusBadRequest,
								)
							}

							return
						}

						// 根据任务 ID 返回对应结果，
						// 不依赖并发请求到达的顺序。
						prompt, isTask := findDAGTaskPrompt(
							request,
						)

						if isTask {
							taskCalls.Add(1)

							if request.Stream != tt.stream {
								t.Error(
									"unexpected task streaming mode",
								)
							}

							var answer string

							switch prompt.TaskID {
							case "read_config":
								if len(prompt.Dependencies) != 0 {
									t.Error(
										"read_config should be a root task",
									)
								}

								answer = "port=8080"

							case "read_log":
								if len(prompt.Dependencies) != 0 {
									t.Error(
										"read_log should be a root task",
									)
								}

								answer = "address already in use"

							case "diagnosis":
								if len(prompt.Dependencies) != 2 {
									t.Error(
										"missing diagnosis dependencies",
									)
								}

								if prompt.Dependencies["read_config"].Answer !=
									"port=8080" {
									t.Error("missing config result")
								}

								if prompt.Dependencies["read_log"].Answer !=
									"address already in use" {
									t.Error("missing log result")
								}

								answer = "Port conflict"

							default:
								t.Error("unexpected DAG task")

								w.WriteHeader(
									http.StatusBadRequest,
								)

								return
							}

							if request.Stream {
								writeStreamCompletion(w, answer)
							} else {
								writeCompletion(
									w,
									answer,
									"stop",
									nil,
								)
							}

							return
						}

						// Synthesis。
						if request.Stream {
							t.Error("synthesis should not stream")
						}

						writeCompletion(
							w,
							"Service startup failed due to port conflict",
							"stop",
							nil,
						)
					},
				),
			)
			defer server.Close()

			extra := []string{
				"--mode", "dag",
			}

			if tt.stream {
				extra = append(
					extra,
					"--stream",
				)
			}

			extra = append(
				extra,
				"Diagnose service startup failure",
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

			expectedAnswer :=
				"Service startup failed due to port conflict\n"

			if stdout.String() != expectedAnswer {
				t.Fatalf(
					"unexpected stdout: %q",
					stdout.String(),
				)
			}

			// Planning 1 + Tasks 3 + Synthesis 1 + Verify 1
			if modelCalls.Load() != 6 {
				t.Fatalf(
					"incorrect model calls: %d",
					modelCalls.Load(),
				)
			}

			if taskCalls.Load() != 3 {
				t.Fatal("incorrect task calls")
			}

			logs := stderr.String()

			for _, expected := range []string{
				"DAG Plan",
				"DAG Execution",
				"Task: read_config",
				"Task: read_log",
				"Task: diagnosis",
				"Depends on: read_config, read_log",
				"Verification 1: passed=true",
				"Status: succeeded",
				"Model calls: 6",
				"Tool calls: 0",
				"Input tokens: 60",
				"Output tokens: 30",
				"Total tokens: 90",
			} {
				assertContains(t, logs, expected)
			}

			if tt.stream {
				for _, expected := range []string{
					"[Task read_config]",
					"[Task read_log]",
					"[Task diagnosis]",
					"[Agent] Run succeeded",
				} {
					assertContains(t, logs, expected)
				}
			}
		})
	}
}

// 验证 DAG 执行失败时，仍然保留之前成功任务的结果。
func TestCLIDAGPartialResult(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	const planJSON = `{
		"tasks": [
			{
				"id": "read_config",
				"goal": "Read configuration",
				"depends_on": []
			},
			{
				"id": "check_port",
				"goal": "Check port",
				"depends_on": ["read_config"]
			},
			{
				"id": "diagnosis",
				"goal": "Diagnose failure",
				"depends_on": ["check_port"]
			}
		]
	}`

	for _, stream := range []bool{false, true} {
		name := "non-streaming"

		if stream {
			name = "streaming"
		}

		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(
					func(
						w http.ResponseWriter,
						r *http.Request,
					) {
						request, ok := readChatRequest(t, w, r)
						if !ok {
							return
						}

						switch calls.Add(1) {
						case 1:
							writeCompletion(
								w,
								planJSON,
								"stop",
								nil,
							)

						case 2:
							prompt, ok := findDAGTaskPrompt(
								request,
							)

							if !ok || prompt.TaskID != "read_config" {
								t.Error("unexpected task")
							}

							if request.Stream {
								writeStreamCompletion(
									w,
									"port=8080",
								)
							} else {
								writeCompletion(
									w,
									"port=8080",
									"stop",
									nil,
								)
							}

						default:
							t.Error("model budget exceeded")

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

			args := []string{
				"--mode", "dag",
				"--max-model-calls", "2",
			}

			if stream {
				args = append(args, "--stream")
			}

			args = append(args, "diagnose service")

			err := Run(
				context.Background(),
				testCLIArgs(t, server.URL, args...),
				&stdout,
				&stderr,
			)

			if !errors.Is(err, runtime.ErrBudgetExceeded) {
				t.Fatalf("unexpected error: %v", err)
			}

			if calls.Load() != 2 {
				t.Fatal("model budget was exceeded")
			}

			// stdout 不能输出未经验证的最终答案。
			if stdout.Len() != 0 {
				t.Fatal("failed run returned final answer")
			}

			logs := stderr.String()

			for _, expected := range []string{
				"Task: read_config\nStatus: succeeded",
				"Answer: port=8080",
				"Task: check_port\nStatus: failed",
				"Task: diagnosis\nStatus: skipped",
				"Status: budget_exceeded",
				"Model calls: 2",
				"Total tokens: 30",
			} {
				assertContains(t, logs, expected)
			}
		})
	}
}

func TestCLIDAGInvalidPlan(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	const planJSON = `{
		"tasks": [
			{
				"id": "A",
				"goal": "Execute A",
				"depends_on": ["B"]
			},
			{
				"id": "B",
				"goal": "Execute B",
				"depends_on": ["A"]
			}
		]
	}`

	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				_, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				calls.Add(1)

				writeCompletion(
					w,
					planJSON,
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
			"--mode", "dag",
			"test invalid plan",
		),
		&stdout,
		&stderr,
	)

	if err == nil {
		t.Fatal("expected DAG compilation error")
	}

	if stdout.Len() != 0 {
		t.Fatal("invalid plan returned final answer")
	}

	if calls.Load() != 1 {
		t.Fatal("invalid plan executed tasks")
	}

	logs := stderr.String()

	assertContains(
		t,
		logs,
		"Task: A\nStatus: not scheduled",
	)

	assertContains(
		t,
		logs,
		"Task: B\nStatus: not scheduled",
	)

	assertContains(t, logs, "Status: failed")
	assertContains(t, logs, "Model calls: 1")
}

func TestCLIDAGVerificationFailed(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "test-key")

	server := httptest.NewServer(
		http.HandlerFunc(
			func(
				w http.ResponseWriter,
				r *http.Request,
			) {
				request, ok := readChatRequest(t, w, r)
				if !ok {
					return
				}

				if request.ResponseFormat != nil {
					switch request.ResponseFormat.JSONSchema.Name {
					case "dag_plan":
						writeCompletion(
							w,
							testDAGPlanJSON,
							"stop",
							nil,
						)

					case "verification":
						writeCompletion(
							w,
							`{"passed":false,"feedback":"Missing evidence"}`,
							"stop",
							nil,
						)

					default:
						w.WriteHeader(
							http.StatusBadRequest,
						)
					}

					return
				}

				writeCompletion(
					w,
					"Unverified answer",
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
			"--mode", "dag",
			"test verification failure",
		),
		&stdout,
		&stderr,
	)

	if !errors.Is(err, runtime.ErrDAGVerificationFailed) {
		t.Fatalf("unexpected error: %v", err)
	}

	if stdout.Len() != 0 {
		t.Fatal("unverified answer returned to stdout")
	}

	logs := stderr.String()

	assertContains(
		t,
		logs,
		"Verification 1: passed=false",
	)

	assertContains(
		t,
		logs,
		"Feedback: Missing evidence",
	)

	assertContains(t, logs, "Status: failed")

	if !strings.Contains(
		logs,
		"Task: diagnosis\nStatus: succeeded",
	) {
		t.Fatal("successful task result was lost")
	}
}
