package keychain

import "errors"

var (
	ErrNotFound = errors.New("secret not found")
)
