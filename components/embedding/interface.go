package embedding

import (
	"context"
)

// Embedder maps each input text to a vector in input order.
type Embedder interface {
	EmbedStrings(ctx context.Context, texts []string, opts ...Option) ([][]float64, error)
}
