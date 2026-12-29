package translate

import "errors"

var (
	ErrNoText          = errors.New("there is no text to translate")
	ErrInvalidRequest  = errors.New("the request is not valid")
	ErrLongInstruction = errors.New("the refinement is too long")
	ErrNoResult        = errors.New("the model returned no text")
	ErrNoProvider      = errors.New("no provider was chosen")
	ErrNotRunning      = errors.New("the provider is not running")
	ErrNotLocal        = errors.New("the profile allows only local models")
	ErrNoModel         = errors.New("the provider has no model to use")
	ErrModelGone       = errors.New("the chosen model is not available")
	ErrTextRejected    = errors.New("the provider did not accept the text")
	ErrSignInRequired  = errors.New("the provider needs a sign-in")
	ErrNotEnabled      = errors.New("the account has not enabled this use")
	ErrNotAllowed      = errors.New("the account may not use this provider")
	ErrUsageLimit      = errors.New("the usage limit was reached")
	ErrUnavailable     = errors.New("the provider is unavailable")
	ErrRefused         = errors.New("the model refused to translate")
	ErrIncomplete      = errors.New("the model stopped before the end")
	ErrInterrupted     = errors.New("the connection dropped before the end")
	ErrTimedOut        = errors.New("the provider took too long")
)
