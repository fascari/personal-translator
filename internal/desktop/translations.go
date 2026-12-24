package desktop

import (
	"context"
	"errors"
	"log/slog"

	"github.com/fascari/personal-translator/internal/translate"
)

const (
	translationDeltaEvent = "translation:delta"
)

type (
	TranslationRequestDTO struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}

	TranslationDTO struct {
		Text     string `json:"text"`
		Provider string `json:"provider"`
		Model    string `json:"model"`

		Cancelled bool `json:"cancelled"`
	}

	TranslationDeltaDTO struct {
		RequestID string `json:"requestId"`
		Provider  string `json:"provider"`
		Model     string `json:"model"`
		Text      string `json:"text"`
	}

	TranslationsOptions struct {
		Translator    translate.Translator
		Emit          func(TranslationDeltaDTO)
		Logger        *slog.Logger
		IsDevelopment func() bool
	}

	TranslationsService struct {
		translator    translate.Translator
		emit          func(TranslationDeltaDTO)
		logger        *slog.Logger
		isDevelopment func() bool
	}
)

func NewTranslationsService(opts TranslationsOptions) *TranslationsService {
	return &TranslationsService{
		translator:    opts.Translator,
		emit:          opts.Emit,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
	}
}

func (s *TranslationsService) Translate(ctx context.Context, req TranslationRequestDTO) (TranslationDTO, error) {
	result, err := s.translator.Translate(ctx, translate.Request{
		Text:    req.Text,
		Profile: translate.Neutral(),
	}, func(delta translate.Delta) {
		s.emit(TranslationDeltaDTO{
			RequestID: req.ID,
			Provider:  delta.Provider,
			Model:     delta.Model,
			Text:      delta.Text,
		})
	})
	if ctx.Err() != nil {
		return TranslationDTO{Cancelled: true}, nil
	}
	if err != nil {
		message := translationMessage(err)
		s.logFailure(message, err)
		return TranslationDTO{}, message
	}

	if s.isDevelopment() {
		s.logger.Info("translation completed", "prompt_tokens", result.PromptTokens)
	}
	return TranslationDTO{
		Text:     result.Text,
		Provider: result.Provider,
		Model:    result.Model,
	}, nil
}

func (s *TranslationsService) logFailure(message userMessage, err error) {
	attrs := []any{"reason", string(message)}
	if s.isDevelopment() {
		attrs = append(attrs, "error", err)
	}
	s.logger.Warn("translation did not complete", attrs...)
}

func translationMessage(err error) userMessage {
	switch {
	case errors.Is(err, translate.ErrNoText):
		return "There is no text to translate."
	case errors.Is(err, translate.ErrNoResult):
		return "The model returned no text. Try again."
	case errors.Is(err, translate.ErrSignInRequired):
		return "You need to sign in again. Open Account and connections to continue."
	case errors.Is(err, translate.ErrNotAllowed):
		return "This account can't be used for translations. Check it in Account and connections."
	case errors.Is(err, translate.ErrUsageLimit):
		return "The usage limit of this account was reached. Check its plan usage and try again later."
	case errors.Is(err, translate.ErrUnavailable):
		return "The provider can't be reached right now. Try again in a moment."
	case errors.Is(err, translate.ErrRefused):
		return "The model declined to translate this text."
	case errors.Is(err, translate.ErrIncomplete):
		return "The model stopped before the end, so the partial result was discarded. Try again."
	case errors.Is(err, translate.ErrInterrupted):
		return "The connection dropped before the result was complete. Try again."
	case errors.Is(err, translate.ErrTimedOut):
		return "The provider took too long to answer. Try again."
	default:
		return "The translation could not be completed. Try again."
	}
}
