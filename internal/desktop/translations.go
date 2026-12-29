package desktop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/profile"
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
	failureLocalOnly      = "local_only"
	failureOther          = "other"
)

type (
	TranslationRequestDTO struct {
		ID             string `json:"id"`
		Operation      string `json:"operation"`
		Tone           string `json:"tone"`
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
		ProfileID      string `json:"profileId"`
		Text           string `json:"text"`

		Refinement *RefinementDTO `json:"refinement,omitempty"`
	}

	RefinementDTO struct {
		HistoryID   int64  `json:"historyId"`
		Previous    string `json:"previous"`
		Instruction string `json:"instruction"`
	}

	TranslationDTO struct {
		Text     string `json:"text"`
		Provider string `json:"provider"`
		Model    string `json:"model"`

		HistoryID     int64 `json:"historyId"`
		HistoryFailed bool  `json:"historyFailed"`

		OtherFailures []FailedAttemptDTO `json:"otherFailures,omitempty"`

		Cancelled bool                   `json:"cancelled"`
		Failure   *TranslationFailureDTO `json:"failure,omitempty"`
	}

	TranslationFailureDTO struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
	}

	FailedAttemptDTO struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Message  string `json:"message"`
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
		Attempt   int    `json:"attempt"`
	}

	TranslationsOptions struct {
		Translator    translate.Translator
		Profiles      profile.Store
		History       history.Store
		Emit          func(TranslationDeltaDTO)
		Logger        *slog.Logger
		IsDevelopment func() bool
	}

	TranslationsService struct {
		translator    translate.Translator
		profiles      profile.Store
		history       history.Store
		emit          func(TranslationDeltaDTO)
		logger        *slog.Logger
		isDevelopment func() bool
	}
)

func NewTranslationsService(opts TranslationsOptions) *TranslationsService {
	return &TranslationsService{
		translator:    opts.Translator,
		profiles:      opts.Profiles,
		history:       opts.History,
		emit:          opts.Emit,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
	}
}

func (s *TranslationsService) Translate(ctx context.Context, req TranslationRequestDTO) TranslationDTO {
	result, voice, err := s.run(ctx, req)
	if ctx.Err() != nil {
		return TranslationDTO{Cancelled: true}
	}
	if err != nil {
		failure := translationFailure(err)
		s.logFailure(failure, err)
		done := TranslationDTO{Failure: &failure}
		if chain, ok := errors.AsType[chainError](err); ok {
			done.OtherFailures = s.explainAttempts(chain.failed[1:])
		}
		return done
	}

	if s.isDevelopment() {
		s.logger.Info("translation completed", "prompt_tokens", result.PromptTokens)
	}
	done := TranslationDTO{
		Text:     result.Text,
		Provider: result.Provider,
		Model:    result.Model,

		OtherFailures: s.explainAttempts(result.Failed),
	}
	done.HistoryID, err = s.saveToHistory(ctx, req, voice, result)
	if err != nil {
		s.logger.Error("save a result to the history", "error", err)
		done.HistoryFailed = true
	}
	return done
}

func (s *TranslationsService) explainAttempts(attempts []translate.Attempt) []FailedAttemptDTO {
	var explained []FailedAttemptDTO
	for _, a := range attempts {
		failure := translationFailure(a.Err)
		s.logFailure(failure, a.Err)
		explained = append(explained, FailedAttemptDTO{
			Provider: a.Provider,
			Model:    a.Model,
			Message:  failure.Message,
		})
	}
	return explained
}

func (s *TranslationsService) saveToHistory(ctx context.Context, req TranslationRequestDTO, voice string, result translate.Result) (int64, error) {
	var replaced int64
	if req.Refinement != nil {
		replaced = req.Refinement.HistoryID
	}
	return s.history.SaveIfEnabled(ctx, history.Entry{
		ID:             replaced,
		Operation:      req.Operation,
		SourceLanguage: req.SourceLanguage,
		TargetLanguage: req.TargetLanguage,
		Tone:           req.Tone,
		Profile:        voice,
		Provider:       result.Provider,
		Model:          result.Model,
		Source:         req.Text,
		Result:         result.Text,
	})
}

func (s *TranslationsService) run(ctx context.Context, req TranslationRequestDTO) (result translate.Result, voice string, err error) {
	chosen, err := s.profiles.Fetch(ctx, req.ProfileID)
	if err != nil {
		return translate.Result{}, "", err
	}
	result, err = s.translator.Run(ctx, translate.Request{
		Operation: translate.Operation(req.Operation),
		Tone:      translate.Tone(req.Tone),
		Source:    translate.Language(req.SourceLanguage),
		Target:    translate.Language(req.TargetLanguage),
		Text:      req.Text,
		Profile:   newVoice(chosen),

		Refinement: req.Refinement.toRefinement(),
	}, func(delta translate.Delta) {
		s.emit(TranslationDeltaDTO{
			RequestID: req.ID,
			Provider:  delta.Provider,
			Model:     delta.Model,
			Text:      delta.Text,
			Attempt:   delta.Attempt,
		})
	})
	return result, chosen.Name, err
}

func (d *RefinementDTO) toRefinement() *translate.Refinement {
	if d == nil {
		return nil
	}
	return &translate.Refinement{
		Previous:    d.Previous,
		Instruction: d.Instruction,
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
	failures := append(requestFailures(), providerFailures()...)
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
		Message: "The request could not be completed. Try again.",
	}
}

func requestFailures() []explainedFailure {
	return []explainedFailure{
		{
			cause:   translate.ErrNoText,
			message: "There is no text to work on.",
		},
		{
			cause:   translate.ErrLongInstruction,
			message: fmt.Sprintf("The change can have at most %d characters.", translate.MaxInstruction),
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
			cause:   profile.ErrNotFound,
			message: "This profile no longer exists. Choose another one.",
		},
		{
			cause:   translate.ErrNotLocal,
			kind:    failureLocalOnly,
			message: "This profile uses only models on this Mac. Switch to Ollama on this Mac, or choose another profile.",
		},
	}
}

func providerFailures() []explainedFailure {
	return []explainedFailure{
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
			cause:   translate.ErrModelGone,
			message: "This model is not available anymore.",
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
			message: "The model declined to work on this text.",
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
