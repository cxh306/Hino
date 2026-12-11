package document

import (
	"context"
	"hino/schema"
)

type Source struct{ URI string }
type Loader interface {
	Load(context.Context, Source, ...LoaderOption) ([]*schema.Document, error)
}
type Transformer interface {
	Transform(context.Context, []*schema.Document, ...TransformerOption) ([]*schema.Document, error)
}
