package compose

import "fmt"

func newStreamReadError(err error) error {
	return fmt.Errorf(
		"failed to read from stream. error: %w",
		err,
	)
}
