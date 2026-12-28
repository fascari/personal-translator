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
	ErrRequestRejected = errors.New("the request was rejected")
	ErrUnavailable     = errors.New("ollama is unavailable")
	ErrFailed          = errors.New("the model failed")
	ErrIncomplete      = errors.New("the answer is incomplete")
	ErrInterrupted     = errors.New("the answer was interrupted")
)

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
