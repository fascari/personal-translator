package openai

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound               = errors.New("not found")
	ErrSignInInProgress       = errors.New("a sign-in is already in progress")
	ErrSignInCancelled        = errors.New("the sign-in was cancelled")
	ErrSignInTimedOut         = errors.New("the sign-in timed out")
	ErrClosed                 = errors.New("sign-in is closed")
	ErrAccessDenied           = errors.New("access was denied in the browser")
	ErrAuthorizationFailed    = errors.New("authorization failed")
	ErrRegistrationIncomplete = errors.New("sign-in returned no client id")
	ErrClientMismatch         = errors.New("sign-in returned a different client id")
	ErrAccountMismatch        = errors.New("signed in with a different account")
	ErrCodeRejected           = errors.New("authorization code was rejected")
	ErrInvalidIDToken         = errors.New("invalid ID token")
	ErrInvalidTokenResponse   = errors.New("invalid token response")

	errNoAccount          = errors.New("no saved account")
	errCorruptCredentials = errors.New("corrupt credentials")
	errLoopbackStopped    = errors.New("the sign-in listener stopped")
)

type ResponseError struct {
	Status    int
	Code      string
	RequestID string
}

func (e ResponseError) Error() string {
	return fmt.Sprintf("the server answered %d, code %q, request id %q", e.Status, e.Code, e.RequestID)
}

func (ResponseError) Is(target error) bool {
	_, ok := target.(ResponseError)
	return ok
}
