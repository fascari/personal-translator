package settings

import "errors"

var (
	ErrNotSaved = errors.New("the setting was never saved")
)
