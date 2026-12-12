package oncall

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hino/components/model"
	"hino/components/tool"
	"hino/components/tool/builtin"
	"hino/schema"
)

const incidentLogs = `
10:14:58 INFO order-service started
10:15:03 WARN database connection pool exhausted
10:15:04 ERROR failed to acquire database connection
10:15:05 ERROR POST /orders status=503
10:15:08 WARN database connection acquisition timeout
`

const incidentQuestion = "order-service 出现大量 HTTP 503"

func newLogTool(t *testing.T) tool.InvokableTool {
	t.Helper()

	root := t.TempDir()

	err := os.WriteFile(
		filepath.Join(root, "order-service.log"),
		[]byte(incidentLogs),
		0600,
	)
	if err != nil {
		t.Fatal(err)
	}

	logTool, err := builtin.NewReadLogTool(root)
	if err != nil {
		t.Fatal(err)
	}

	return logTool
}

func TestDiagnose(t *testing.T) {
	report := "数据库连接池耗尽，导致订单接口返回503，根因待确认。"

	chatModel := model.NewMockModel(
		model.MockStep{
			Chunks: []*schema.Message{
				{
					Role:    schema.Assistant,
					Content: report,
				},
			},
		},
	)

	result, err := Diagnose(
		context.Background(),
		chatModel,
		newLogTool(t),
		incidentQuestion,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Content != report {
		t.Fatalf("unexpected report: %s", result.Content)
	}

	if chatModel.CallCount() != 1 {
		t.Fatal("expected exactly one model call")
	}

	request := chatModel.Requests()[0]

	if len(request.Input) != 2 {
		t.Fatal("incorrect message count")
	}

	if request.Input[0].Role != schema.System {
		t.Fatal("missing system prompt")
	}

	if request.Input[1].Role != schema.User {
		t.Fatal("incorrect user message role")
	}

	content := request.Input[1].Content

	for _, expected := range []string{
		incidentQuestion,
		"database connection pool exhausted",
		"failed to acquire database connection",
		"status=503",
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("missing evidence: %s", expected)
		}
	}

	if len(request.Options.Tools) != 0 {
		t.Fatal("unexpected model tool binding")
	}
}

func TestDiagnoseLogError(t *testing.T) {
	// 日志目录为空。
	logTool, err := builtin.NewReadLogTool(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	chatModel := model.NewMockModel()

	result, err := Diagnose(
		context.Background(),
		chatModel,
		logTool,
		incidentQuestion,
	)

	if err == nil || result != nil {
		t.Fatalf("got %v, %v", result, err)
	}

	if chatModel.CallCount() != 0 {
		t.Fatal("model called without log evidence")
	}
}

func TestDiagnoseModelError(t *testing.T) {
	expected := errors.New("model unavailable")

	chatModel := model.NewMockModel(
		model.MockStep{
			Err: expected,
		},
	)

	result, err := Diagnose(
		context.Background(),
		chatModel,
		newLogTool(t),
		incidentQuestion,
	)

	if result != nil || !errors.Is(err, expected) {
		t.Fatalf("got %v, %v", result, err)
	}
}

func TestDiagnoseEmptyQuestion(t *testing.T) {
	chatModel := model.NewMockModel()

	result, err := Diagnose(
		context.Background(),
		chatModel,
		newLogTool(t),
		"   ",
	)

	if result != nil || err == nil {
		t.Fatalf("got %v, %v", result, err)
	}

	if chatModel.CallCount() != 0 {
		t.Fatal("unexpected model call")
	}
}
