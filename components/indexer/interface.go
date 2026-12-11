package indexer

import (
	"context"
	"hino/schema"
)

// Indexer stores documents and returns their assigned IDs.
type Indexer interface {
	Store(ctx context.Context, docs []*schema.Document, opts ...Option) (ids []string, err error)
}
