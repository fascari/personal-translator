package history

import "errors"

var (
	ErrNotFound         = errors.New("history entry not found")
	ErrUnknownRetention = errors.New("unknown history retention")
	ErrUnknownRating    = errors.New("unknown history rating")
)
