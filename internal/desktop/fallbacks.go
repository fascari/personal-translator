package desktop

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/settings"
)

type (
	FallbackDTO struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}

	FallbacksOptions struct {
		Preferences settings.Store
		Logger      *slog.Logger
		Changed     func()
	}

	FallbacksService struct {
		preferences settings.Store
		logger      *slog.Logger
		changed     func()
	}
)

func NewFallbacksService(opts FallbacksOptions) *FallbacksService {
	return &FallbacksService{
		preferences: opts.Preferences,
		logger:      opts.Logger,
		changed:     opts.Changed,
	}
}

func (s *FallbacksService) List(ctx context.Context) ([]FallbackDTO, error) {
	saved, err := s.preferences.Fallbacks(ctx)
	if err != nil {
		s.logger.Error("list the fallbacks", "error", err)
		return nil, userMessage("The fallback list could not be read.")
	}
	listed := make([]FallbackDTO, 0, len(saved))
	for _, f := range saved {
		listed = append(listed, FallbackDTO(f))
	}
	return listed, nil
}

func (s *FallbacksService) Save(ctx context.Context, fallbacks []FallbackDTO) error {
	const message = userMessage("The fallback list could not be saved. Try again.")

	chosen, err := newFallbacks(fallbacks)
	if err != nil {
		s.logger.Error("save the fallbacks", "error", err)
		return message
	}
	if err := s.preferences.SaveFallbacks(ctx, chosen); err != nil {
		s.logger.Error("save the fallbacks", "error", err)
		return message
	}
	s.changed()
	return nil
}

func newFallbacks(listed []FallbackDTO) ([]settings.Fallback, error) {
	chosen := make([]settings.Fallback, 0, len(listed))
	seen := map[FallbackDTO]bool{}
	for _, f := range listed {
		provider := connection.Provider(f.Provider)
		isKnown := provider == connection.ProviderChatGPT || provider == connection.ProviderOllama
		if !isKnown || f.Model == "" || seen[f] {
			return nil, fmt.Errorf("fallback to %q of %q: %w", f.Model, f.Provider, errInvalidFallback)
		}
		seen[f] = true
		chosen = append(chosen, settings.Fallback(f))
	}
	return chosen, nil
}
