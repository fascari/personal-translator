package update

import "errors"

var (
	ErrNoChecksum = errors.New("the release has no checksum for its ZIP")
)
