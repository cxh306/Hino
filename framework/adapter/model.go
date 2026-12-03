package adapter

import (
	"hino/components/model"
	"hino/framework/runnable"
	"hino/schema"
)

func AdaptChatModel(
	chatModel model.ChatModel,
) runnable.Runnable[schema.GenerateRequest, *schema.GenerateResponse] {
	return runnable.RunnableFunc[
		schema.GenerateRequest,
		*schema.GenerateResponse,
	](chatModel.Generate)
}
