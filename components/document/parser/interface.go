package parser

import (
	"context"
	"hino/schema"
	"io"
)

type Parser interface {
	Parse(context.Context, io.Reader, ...Option) ([]*schema.Document, error)
}
