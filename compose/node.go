package compose

import (
	"context"
	"fmt"
	"reflect"

	"hino/components/model"
	"hino/schema"
)

type graphNode struct {
	cr *composableRunnable

	preHandler  *stateHandler
	postHandler *stateHandler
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

func (n *graphNode) invoke(
	ctx context.Context,
	input any,
) (any, error) {
	var err error

	if n.preHandler != nil {
		input, err = n.preHandler.invoke(
			ctx,
			input,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"state pre handler failed: %w",
				err,
			)
		}
	}

	output, err := n.cr.i(ctx, input)

	if err != nil {
		return nil, err
	}

	if n.postHandler != nil {
		output, err = n.postHandler.invoke(
			ctx,
			output,
		)

		if err != nil {
			return nil, fmt.Errorf(
				"state post handler failed: %w",
				err,
			)
		}
	}

	return output, nil
}
