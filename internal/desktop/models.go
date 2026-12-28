package desktop

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/fascari/personal-translator/internal/connection"
)

type (
	ModelDTO struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}

	ModelsDTO struct {
		Models   []ModelDTO `json:"models"`
		Selected string     `json:"selected"`
	}

	// modelSource selects the default of the provider, because only the provider knows it.
	modelSource interface {
		Models(ctx context.Context) (ModelsDTO, error)
	}

	ModelsOptions struct {
		Connections   connection.Store
		Sources       map[connection.Provider]modelSource
		Logger        *slog.Logger
		IsDevelopment func() bool
	}

	ModelsService struct {
		connections   connection.Store
		sources       map[connection.Provider]modelSource
		logger        *slog.Logger
		isDevelopment func() bool
	}
)

func NewModelsService(opts ModelsOptions) *ModelsService {
	return &ModelsService{
		connections:   opts.Connections,
		sources:       opts.Sources,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
	}
}

func (s *ModelsService) List(ctx context.Context, provider string) (ModelsDTO, error) {
	models, err := s.withChoice(ctx, connection.Provider(provider))
	if err != nil {
		message := userMessage("The models could not be read.")
		s.logger.Warn("list models", append(failureAttrs(s.isDevelopment, message, err), "provider", provider)...)
		return ModelsDTO{}, message
	}
	return models, nil
}

func (s *ModelsService) withChoice(ctx context.Context, provider connection.Provider) (ModelsDTO, error) {
	source, ok := s.sources[provider]
	if !ok {
		return ModelsDTO{}, fmt.Errorf("provider %q has no models", provider)
	}
	saved, err := s.connections.FetchByProvider(ctx, provider)
	if err != nil {
		return ModelsDTO{}, err
	}
	models, err := source.Models(ctx)
	if err != nil {
		return ModelsDTO{}, fmt.Errorf("listing the models of %s: %w", provider, err)
	}
	isListed := slices.ContainsFunc(models.Models, func(m ModelDTO) bool {
		return m.ID == saved.Model
	})
	if isListed {
		models.Selected = saved.Model
	}
	return models, nil
}

func (s *ModelsService) Choose(ctx context.Context, provider string, model string) error {
	if err := s.saveChoice(ctx, connection.Provider(provider), model); err != nil {
		s.logger.Error("choose a model", "provider", provider, "error", err)
		return userMessage("The model could not be changed. Try again.")
	}
	return nil
}

func (s *ModelsService) saveChoice(ctx context.Context, provider connection.Provider, model string) error {
	saved, err := s.connections.FetchByProvider(ctx, provider)
	if err != nil {
		return err
	}
	return s.connections.SaveModel(ctx, saved.ID, model)
}
