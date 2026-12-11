package retriever

import (
	"context"
	"hino/schema"
)

// Retriever returns matching documents in relevance order.
type Retriever interface {
	Retrieve(ctx context.Context, query string, opts ...Option) ([]*schema.Document, error)
}
