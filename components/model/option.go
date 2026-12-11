package model

import "hino/schema"

type Options struct {
	Temperature *float32
	Model       *string
	TopP        *float32
	MaxTokens   *int
	Stop        []string

	Tools            []*schema.ToolInfo
	ToolChoice       *schema.ToolChoice
	AllowedToolNames []string
}

type Option struct {
	apply             func(opts *Options)
	implSpecificOptFn any
}
