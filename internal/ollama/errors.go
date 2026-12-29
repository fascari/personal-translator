package ollama

import (
	"errors"
	"fmt"
	"net/http"
)

var (
	ErrInvalidHost     = errors.New("the Ollama address is not valid")
	ErrNotRunning      = errors.New("no Ollama server answered")
	ErrUnreadable      = errors.New("the answer is not from Ollama")
	ErrNoModel         = errors.New("no local model is available")
	ErrModelGone       = errors.New("the chosen model is not installed")
	ErrRequestRejected = errors.New("the request was rejected")
	ErrUnavailable     = errors.New("ollama is unavailable")
	ErrFailed          = errors.New("the model failed")
	ErrIncomplete      = errors.New("the answer is incomplete")
	ErrInterrupted     = errors.New("the answer was interrupted")
)

type (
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

func statusError(status int) error {
	return fmt.Errorf("%w: the server answered %d", statusClass(status), status)
}

func statusClass(status int) error {
	switch status {
	case http.StatusNotFound:
		return ErrNoModel
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge:
		return ErrRequestRejected
	default:
		return ErrUnavailable
	}
}
