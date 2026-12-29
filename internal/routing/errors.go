package routing

import "errors"

var (
	ErrUnknownBilling = errors.New("the billing of the provider is not known")
	ErrMeteredBilling = errors.New("the provider charges per use and was not allowed")
	ErrNotLocal       = errors.New("the provider is not local")
)
