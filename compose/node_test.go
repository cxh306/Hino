package compose

import (
	"context"
	"errors"
	"hino/components/model"
	"hino/schema"
	"io"
	"reflect"
	"testing"
)

type nodeTestModel struct {
	generateCalls int
	streamCalls   int

	lastContext context.Context
	lastInput   []*schema.Message
	lastOptions *model.Options

	err error
}

func (m *nodeTestModel) Generate(
	ctx context.Context,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.Message, error) {
	m.generateCalls++
	m.lastContext = ctx
	m.lastInput = input
	m.lastOptions = model.GetCommonOptions(nil, opts...)

	if m.err != nil {
		return nil, m.err
	}

	return schema.AssistantMessage("Hello Hino", nil), nil
}

func (m *nodeTestModel) Stream(
	ctx context.Context,
	input []*schema.Message,
	opts ...model.Option,
) (*schema.StreamReader[*schema.Message], error) {
	m.streamCalls++
	m.lastContext = ctx
	m.lastInput = input
	m.lastOptions = model.GetCommonOptions(nil, opts...)

	if m.err != nil {
		return nil, m.err
	}

	return schema.StreamReaderFromArray(
		[]*schema.Message{
			schema.AssistantMessage("Hello ", nil),
			schema.AssistantMessage("Hino", nil),
		},
	), nil
}

var _ model.BaseChatModel = (*nodeTestModel)(nil)

func TestChatModelNodeInvoke(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	m := &nodeTestModel{}

	node, err := newChatModelNode(m)
	if err != nil {
		t.Fatal(err)
	}

	if node.inputType() != reflect.TypeFor[[]*schema.Message]() {
		t.Fatal("unexpected input type")
	}

	if node.outputType() != reflect.TypeFor[*schema.Message]() {
		t.Fatal("unexpected output type")
	}

	if node.cr.optionType != reflect.TypeFor[model.Option]() {
		t.Fatal("unexpected option type")
	}

	messages := []*schema.Message{
		schema.UserMessage("hello"),
	}

	output, err := node.cr.i(
		ctx,
		messages,
		model.WithTemperature(0.5),
	)
	if err != nil {
		t.Fatal(err)
	}

	msg, ok := output.(*schema.Message)
	if !ok || msg.Content != "Hello Hino" {
		t.Fatalf("unexpected output: %v", output)
	}

	if m.generateCalls != 1 || m.streamCalls != 0 {
		t.Fatal("expected native Generate")
	}

	if m.lastContext != ctx {
		t.Fatal("context was not forwarded")
	}

	if !reflect.DeepEqual(m.lastInput, messages) {
		t.Fatal("input was not forwarded")
	}

	if m.lastOptions.Temperature == nil ||
		*m.lastOptions.Temperature != 0.5 {
		t.Fatal("model option was not forwarded")
	}
}

func TestChatModelNodeTransform(t *testing.T) {
	ctx := context.Background()

	m := &nodeTestModel{}
	node, err := newChatModelNode(m)
	if err != nil {
		t.Fatal(err)
	}

	input := schema.StreamReaderFromArray(
		[][]*schema.Message{
			{schema.UserMessage("hello")},
		},
	)

	output, err := node.cr.t(
		ctx,
		packStreamReader(input),
	)
	if err != nil {
		t.Fatal(err)
	}

	reader, ok := unpackStreamReader[*schema.Message](output)
	if !ok {
		t.Fatal("unexpected stream type")
	}
	defer reader.Close()

	var content string
	var chunks int

	for {
		msg, err := reader.Recv()

		if err == io.EOF {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		content += msg.Content
		chunks++
	}

	if content != "Hello Hino" {
		t.Fatalf("unexpected content: %s", content)
	}

	if chunks != 2 {
		t.Fatalf("expected 2 chunks, got %d", chunks)
	}

	if m.streamCalls != 1 || m.generateCalls != 0 {
		t.Fatal("expected native Stream")
	}
}

func TestNodeAdapterHeterogeneous(t *testing.T) {
	ctx := context.Background()

	promptLambda := InvokableLambda(
		func(ctx context.Context, input string) ([]*schema.Message, error) {
			return []*schema.Message{
				schema.UserMessage(input),
			}, nil
		},
	)

	promptNode, err := newLambdaNode(promptLambda)
	if err != nil {
		t.Fatal(err)
	}

	modelNode, err := newChatModelNode(&nodeTestModel{})
	if err != nil {
		t.Fatal(err)
	}

	outputNode, err := newLambdaNode(
		InvokableLambda(
			func(
				ctx context.Context,
				msg *schema.Message,
			) (string, error) {
				return msg.Content, nil
			},
		),
	)
	if err != nil {
		t.Fatal(err)
	}

	nodes := []*graphNode{
		promptNode,
		modelNode,
		outputNode,
	}

	var value any = "hello"

	for _, node := range nodes {
		value, err = node.cr.i(ctx, value)
		if err != nil {
			t.Fatal(err)
		}
	}

	if value != "Hello Hino" {
		t.Fatalf("unexpected output: %v", value)
	}

	if promptNode.cr != promptLambda.executor {
		t.Fatal("lambda executor should be reused")
	}
}

func TestNodeAdapterInvalidInput(t *testing.T) {
	if _, err := newChatModelNode(nil); err == nil {
		t.Fatal("expected nil model error")
	}

	if _, err := newLambdaNode(nil); err == nil {
		t.Fatal("expected nil lambda error")
	}

	if _, err := newLambdaNode(&Lambda{}); err == nil {
		t.Fatal("expected empty lambda error")
	}
}

func TestChatModelNodeInvalidOption(t *testing.T) {
	m := &nodeTestModel{}

	node, err := newChatModelNode(m)
	if err != nil {
		t.Fatal(err)
	}

	_, err = node.cr.i(
		context.Background(),
		[]*schema.Message{
			schema.UserMessage("hello"),
		},
		Option{},
	)

	if err == nil {
		t.Fatal("expected invalid option error")
	}

	if m.generateCalls != 0 {
		t.Fatal("model should not execute")
	}
}

func TestChatModelNodeErrorPropagation(t *testing.T) {
	expected := errors.New("model unavailable")

	node, err := newChatModelNode(
		&nodeTestModel{err: expected},
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = node.cr.i(
		context.Background(),
		[]*schema.Message{
			schema.UserMessage("hello"),
		},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("unexpected error: %v", err)
	}
}
