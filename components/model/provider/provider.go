package provider

import "hino/components/model"

type Provider func(
	config Config,
) (model.ChatModel, error)
