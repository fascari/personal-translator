package desktop

import (
	"cmp"
	"context"
	"errors"
	"log/slog"

	"github.com/fascari/personal-translator/internal/translate"
)

const (
	translationDeltaEvent = "translation:delta"

	failureSignInRequired = "sign_in_required"
	failureNotEnabled     = "not_enabled"
	failureNotAllowed     = "not_allowed"
	failureUsageLimit     = "usage_limit"
	failureNotRunning     = "not_running"
	failureNoModel        = "no_model"
	failureOther          = "other"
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

		Cancelled bool                   `json:"cancelled"`
		Failure   *TranslationFailureDTO `json:"failure,omitempty"`
	}

	TranslationFailureDTO struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	}

	explainedFailure struct {
		cause   error
		kind    string
		message string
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

func (s *TranslationsService) Translate(ctx context.Context, req TranslationRequestDTO) TranslationDTO {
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
		return TranslationDTO{Cancelled: true}
	}
	if err != nil {
		failure := translationFailure(err)
		s.logFailure(failure, err)
		return TranslationDTO{Failure: &failure}
	}

	if s.isDevelopment() {
		s.logger.Info("translation completed", "prompt_tokens", result.PromptTokens)
	}
	return TranslationDTO{
		Text:     result.Text,
		Provider: result.Provider,
		Model:    result.Model,
	}
}

func (s *TranslationsService) logFailure(failure TranslationFailureDTO, err error) {
	attrs := []any{"kind", failure.Kind, "reason", failure.Message}
	if s.isDevelopment() {
		attrs = append(attrs, "error", err)
	}
	s.logger.Warn("translation did not complete", attrs...)
}

func translationFailure(err error) TranslationFailureDTO {
	failures := translationFailures()
	for _, f := range failures {
		if errors.Is(err, f.cause) {
			return TranslationFailureDTO{
				Kind:    cmp.Or(f.kind, failureOther),
				Message: f.message,
			}
		}
	}
	return TranslationFailureDTO{
		Kind:    failureOther,
		Message: "The translation could not be completed. Try again.",
	}
}

func translationFailures() []explainedFailure {
	return []explainedFailure{
		{
			cause:   translate.ErrNoText,
			message: "There is no text to translate.",
		},
		{
			cause:   translate.ErrNoResult,
			message: "The model returned no text. Try again.",
		},
		{
			cause:   translate.ErrNoProvider,
			message: "Choose what translates your text first.",
		},
		{
			cause:   translate.ErrNotRunning,
			kind:    failureNotRunning,
			message: "The provider is not running.",
		},
		{
			cause:   translate.ErrNoModel,
			kind:    failureNoModel,
			message: "The provider has no model to translate with.",
		},
		{
			cause:   translate.ErrTextRejected,
			message: "The model could not take this text. It may be too long.",
		},
		{
			cause:   translate.ErrSignInRequired,
			kind:    failureSignInRequired,
			message: "You need to sign in to translate.",
		},
		{
			cause:   translate.ErrNotEnabled,
			kind:    failureNotEnabled,
			message: "This account is not enabled for translations yet.",
		},
		{
			cause:   translate.ErrNotAllowed,
			kind:    failureNotAllowed,
			message: "This account can't be used for translations.",
		},
		{
			cause:   translate.ErrUsageLimit,
			kind:    failureUsageLimit,
			message: "The usage limit of this account was reached.",
		},
		{
			cause:   translate.ErrUnavailable,
			message: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			cause:   translate.ErrRefused,
			message: "The model declined to translate this text.",
		},
		{
			cause:   translate.ErrIncomplete,
			message: "The model stopped before the end, so the partial result was discarded. Try again.",
		},
		{
			cause:   translate.ErrInterrupted,
			message: "The connection dropped before the result was complete. Try again.",
		},
		{
			cause:   translate.ErrTimedOut,
			message: "The provider took too long to answer. Try again.",
		},
	}
}
