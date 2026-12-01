package token

import "hino/schema"

type Counter interface {
	CountInput(request schema.GenerateRequest) int
}
