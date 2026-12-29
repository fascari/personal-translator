package profile

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound   = errors.New("profile not found")
	ErrReadOnly   = errors.New("built-in profiles are read-only")
	ErrUnreadable = errors.New("the document is not a profile")
)

type (
	ErrInvalid struct {
		Reason string
	}

	ErrNewerSchema struct {
		Found int
		Known int
	}
)

func (e ErrInvalid) Error() string {
	return "invalid profile: " + e.Reason
}

func (e ErrNewerSchema) Error() string {
	return fmt.Sprintf("profile schema version %d is newer than the %d this app knows", e.Found, e.Known)
}
