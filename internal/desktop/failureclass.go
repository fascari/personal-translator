package desktop

import (
	"errors"
	"fmt"
)

type (
	failureClass struct {
		cause error
		class error
	}
)

func classify(err error, classes []failureClass) error {
	for _, c := range classes {
		if errors.Is(err, c.cause) {
			return fmt.Errorf("%w: %w", c.class, err)
		}
	}
	return err
}
