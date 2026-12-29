package desktop

import (
	"context"
	"errors"
	"fmt"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/routing"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

var (
	_ translate.Generator = activeGenerator{}
)

type (
	activeGenerator struct {
		preferences settings.Store
		connections connection.Store
		policy      routing.Policy
		generators  map[connection.Provider]translate.Generator
	}
)

func (g activeGenerator) Generate(ctx context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	preferences, err := g.preferences.Preferences(ctx)
	if err != nil {
		return translate.Result{}, fmt.Errorf("reading the active provider: %w", err)
	}
	provider := connection.Provider(preferences.ActiveProvider)
	generator, ok := g.generators[provider]
	if !ok {
		return translate.Result{}, fmt.Errorf("finding provider %q: %w", provider, translate.ErrNoProvider)
	}
	active, err := g.connections.FetchByProvider(ctx, provider)
	if errors.Is(err, connection.ErrNotFound) {
		return translate.Result{}, fmt.Errorf("%w: %w", translate.ErrNoProvider, err)
	}
	if err != nil {
		return translate.Result{}, fmt.Errorf("reading the connection of %s: %w", provider, err)
	}
	policy := g.policy
	policy.LocalOnly = p.LocalOnly
	err = policy.Check(routing.BillingClass(active.BillingClass))
	if errors.Is(err, routing.ErrNotLocal) {
		return translate.Result{}, fmt.Errorf("using %s: %w: %w", provider, translate.ErrNotLocal, err)
	}
	if err != nil {
		return translate.Result{}, fmt.Errorf("using %s: %w", provider, err)
	}
	p.Model = active.Model
	return generator.Generate(ctx, p, onDelta)
}
