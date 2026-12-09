package cli

import (
	"context"
	"errors"
	"fmt"
	"hino/components/model/openai"
	"hino/harness/runtime"
	"testing"
)

func TestCodingRuntimeErrorCode(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("secret: %w", runtime.ErrModelOutputTruncated), "model_output_truncated"},
		{&openai.APIError{StatusCode: 500, Message: "secret"}, "provider_http_500"},
		{context.DeadlineExceeded, "deadline_exceeded"},
		{errors.New("secret"), "execution_error"},
	} {
		if got := codingRuntimeErrorCode(c.err); got != c.want {
			t.Fatalf("got %q want %q", got, c.want)
		}
	}
}
