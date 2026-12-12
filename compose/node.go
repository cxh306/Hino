package compose

import (
	"fmt"
	"reflect"

	"hino/components/model"
	"hino/schema"
)

type graphNode struct {
	cr *composableRunnable
}

func (n *graphNode) inputType() reflect.Type {
	return n.cr.inputType
}

func (n *graphNode) outputType() reflect.Type {
	return n.cr.outputType
}

func newChatModelNode(
	chatModel model.BaseChatModel,
) (*graphNode, error) {
	if chatModel == nil {
		return nil, fmt.Errorf("chat model must not be nil")
	}

	packer := newRunnablePacker[
		[]*schema.Message,
		*schema.Message,
		model.Option,
	](
		chatModel.Generate,
		chatModel.Stream,
		nil,
		nil,
		false,
	)

	return &graphNode{
		cr: packer.toComposableRunnable(),
	}, nil
}

func newLambdaNode(
	lambda *Lambda,
) (*graphNode, error) {
	if lambda == nil {
		return nil, fmt.Errorf("lambda must not be nil")
	}

	if lambda.executor == nil {
		return nil, fmt.Errorf("lambda executor must not be nil")
	}

	return &graphNode{
		cr: lambda.executor,
	}, nil
}

func newToolsNode(
	toolsNode *ToolsNode,
) (*graphNode, error) {
	if toolsNode == nil || toolsNode.executor == nil {
		return nil, fmt.Errorf(
			"tools node is not initialized",
		)
	}

	return newLambdaNode(
		InvokableLambda(toolsNode.Invoke),
	)
}
