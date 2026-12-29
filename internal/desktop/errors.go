package desktop

import "errors"

var (
	errInvalidFallback = errors.New("the fallback is unknown, incomplete or repeated")
)
