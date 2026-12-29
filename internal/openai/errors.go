package openai

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

var (
	ErrNotFound               = errors.New("not found")
	ErrSignInInProgress       = errors.New("a sign-in is already in progress")
	ErrSignInCancelled        = errors.New("the sign-in was cancelled")
	ErrSignInTimedOut         = errors.New("the sign-in timed out")
	ErrClosed                 = errors.New("the ChatGPT session is closed")
	ErrAccessDenied           = errors.New("access was denied in the browser")
	ErrAuthorizationFailed    = errors.New("authorization failed")
	ErrRegistrationIncomplete = errors.New("sign-in returned no client id")
	ErrClientMismatch         = errors.New("sign-in returned a different client id")
	ErrAccountMismatch        = errors.New("signed in with a different account")
	ErrCodeRejected           = errors.New("authorization code was rejected")
	ErrInvalidIDToken         = errors.New("invalid ID token")
	ErrInvalidTokenResponse   = errors.New("invalid token response")
	ErrSignInRequired         = errors.New("ChatGPT needs a sign-in")
	ErrPlanUsageOff           = errors.New("plan usage is not enabled")
	ErrNotAllowed             = errors.New("the account may not use its plan here")
	ErrUsageLimit             = errors.New("the usage limit was reached")
	ErrUnavailable            = errors.New("ChatGPT is unavailable")
	ErrRequestRejected        = errors.New("the request was rejected")
	ErrRefused                = errors.New("the model refused to answer")
	ErrIncomplete             = errors.New("the response is incomplete")
	ErrInterrupted            = errors.New("the response stream was interrupted")
	ErrUnreadableModels       = errors.New("the model list cannot be read")
	ErrNoModel                = errors.New("no model is available")
	ErrModelGone              = errors.New("the chosen model is not listed")
	ErrClientRejected         = errors.New("the registered client was rejected")
	ErrNotRevoked             = errors.New("the session was not confirmed as revoked")

	errNoAccount          = errors.New("no saved account")
	errCorruptCredentials = errors.New("corrupt credentials")
	errTokenRejected      = errors.New("the access token was rejected")
	errSignedOut          = errors.New("the account signed out")
	errNoRevocation       = errors.New("the server has no revocation endpoint")
	errLoopbackStopped    = errors.New("the sign-in listener stopped")
)

type (
	ResponseError struct {
		Status    int
		Code      string
		RequestID string
	}

	AskError struct {
		Model string
		Err   error
	}
)

func (e AskError) Error() string {
	return fmt.Sprintf("asking %s: %v", e.Model, e.Err)
}

func (e AskError) Unwrap() error {
	return e.Err
}

func (e AskError) AskedModel() string {
	return e.Model
}

func (e ResponseError) Error() string {
	return fmt.Sprintf("the server answered %d, code %q, request id %q", e.Status, e.Code, e.RequestID)
}

func newResponseError(resp *http.Response) ResponseError {
	return ResponseError{
		Status:    resp.StatusCode,
		RequestID: resp.Header.Get("x-request-id"),
	}
}

func (e ResponseError) class() error {
	switch e.Code {
	case "subscription_sharing_usage_limit_exceeded":
		return ErrUsageLimit
	case "subscription_sharing_invalid_user":
		return errTokenRejected
	case "subscription_sharing_user_not_eligible":
		return ErrNotAllowed
	case "subscription_sharing_route_not_supported",
		"chatpass_v2_scope_not_authorized", "chatpass_v2_invalid_authorization_context":
		return ErrRequestRejected
	case "subscription_sharing_usage_unavailable", "subscription_sharing_user_unavailable", "server_error", "rate_limit_exceeded":
		return ErrUnavailable
	}
	switch {
	case e.Status == http.StatusUnauthorized:
		return errTokenRejected
	case e.Status == http.StatusForbidden:
		return ErrNotAllowed
	case e.Status == http.StatusTooManyRequests, e.Status >= http.StatusInternalServerError:
		return ErrUnavailable
	default:
		return ErrRequestRejected
	}
}

func (e ResponseError) tokenClass() error {
	switch e.Code {
	case "invalid_grant", "invalid_refresh_token", "token_expired",
		"refresh_token_expired", "refresh_token_invalidated", "refresh_token_reused":
		return ErrSignInRequired
	case "invalid_client":
		return ErrClientRejected
	}
	if e.Status == http.StatusTooManyRequests || e.Status >= http.StatusInternalServerError {
		return ErrUnavailable
	}
	return ErrRequestRejected
}

func errorCode(body []byte) string {
	var document struct {
		Code  string          `json:"code"`
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &document) != nil {
		return ""
	}
	var code string
	if json.Unmarshal(document.Error, &code) == nil {
		return cmp.Or(code, document.Code)
	}
	var nested struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(document.Error, &nested) != nil {
		return document.Code
	}
	return cmp.Or(nested.Code, document.Code)
}
