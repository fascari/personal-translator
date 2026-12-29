package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/routing"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

var (
	_ translate.Generator = chainGenerator{}
)

type (
	chainGenerator struct {
		preferences settings.Store
		connections connection.Store
		policy      routing.Policy
		generators  map[connection.Provider]translate.Generator
		logger      *slog.Logger
	}

	chainError struct {
		failed []translate.Attempt
	}

	askedModel interface {
		error
		AskedModel() string
	}
)

func (e chainError) Error() string {
	return e.failed[0].Err.Error()
}

func (e chainError) Unwrap() error {
	return e.failed[0].Err
}

func (g chainGenerator) Generate(ctx context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	candidates, err := g.candidates(ctx)
	if err != nil {
		return translate.Result{}, err
	}
	policy := g.policy
	policy.LocalOnly = p.LocalOnly
	chain := routing.Chain{
		Policy:     policy,
		Candidates: candidates,
		ReasonOf:   reasonOf,
	}

	var (
		result translate.Result
		asked  int
	)
	failures, err := chain.Walk(ctx, func(c routing.Candidate) (string, error) {
		attempt := asked
		asked++
		if attempt > 0 {
			// Sent before any text, so the window drops the partial result of the last provider.
			onDelta(translate.Delta{
				Provider: providerName(c.Provider),
				Model:    c.Model,
				Attempt:  attempt,
			})
		}
		request := p
		request.Model = c.Model
		// By position too, because a gone active model that is also listed would become the default again.
		request.ExactModel = attempt > 0 || c != candidates[0]
		generated, err := g.generators[connection.Provider(c.Provider)].Generate(ctx, request, func(d translate.Delta) {
			d.Attempt = attempt
			onDelta(d)
		})
		result = generated
		if failure, ok := errors.AsType[askedModel](err); ok {
			return failure.AskedModel(), err
		}
		if err == nil && strings.TrimSpace(generated.Text) == "" {
			return generated.Model, translate.ErrNoResult
		}
		return "", err
	})
	if ctx.Err() != nil {
		return translate.Result{}, ctx.Err()
	}
	asks := slices.DeleteFunc(slices.Clone(failures), func(f routing.Failure) bool {
		return reasonOf(f.Err) == routing.Blocked
	})
	if err == nil {
		result.Failed = newAttempts(asks)
		return result, nil
	}
	if len(asks) == 0 {
		asks = failures[:1]
	}
	return translate.Result{}, chainError{failed: newAttempts(asks)}
}

func (g chainGenerator) candidates(ctx context.Context) ([]routing.Candidate, error) {
	preferences, err := g.preferences.Preferences(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the active provider: %w", err)
	}
	provider := connection.Provider(preferences.ActiveProvider)
	if _, ok := g.generators[provider]; !ok {
		return nil, fmt.Errorf("finding provider %q: %w", provider, translate.ErrNoProvider)
	}
	active, err := g.connections.FetchByProvider(ctx, provider)
	if errors.Is(err, connection.ErrNotFound) {
		return nil, fmt.Errorf("%w: %w", translate.ErrNoProvider, err)
	}
	if err != nil {
		return nil, fmt.Errorf("reading the connection of %s: %w", provider, err)
	}
	fallbacks, err := g.fallbacks(ctx)
	if err != nil {
		// Not returned, because the active provider can still answer.
		g.logger.Error("read the fallbacks", "error", err)
	}
	return append([]routing.Candidate{newCandidate(active, active.Model)}, fallbacks...), nil
}

func (g chainGenerator) fallbacks(ctx context.Context) ([]routing.Candidate, error) {
	fallbacks, err := g.preferences.Fallbacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the fallback list: %w", err)
	}
	var candidates []routing.Candidate
	for _, f := range fallbacks {
		saved, err := g.connections.FetchByProvider(ctx, connection.Provider(f.Provider))
		if err != nil && !errors.Is(err, connection.ErrNotFound) {
			return nil, fmt.Errorf("reading the connection of %s: %w", f.Provider, err)
		}
		_, isKnown := g.generators[connection.Provider(f.Provider)]
		if isKnown && err == nil && saved.Status == connection.StatusConnected {
			candidates = append(candidates, newCandidate(saved, f.Model))
		}
	}
	return candidates, nil
}

func newCandidate(c connection.Connection, model string) routing.Candidate {
	return routing.Candidate{
		Provider: string(c.Provider),
		Model:    model,
		Billing:  routing.BillingClass(c.BillingClass),
	}
}

func newAttempts(failures []routing.Failure) []translate.Attempt {
	var attempts []translate.Attempt
	for _, f := range failures {
		err := fmt.Errorf("using %s: %w", f.Candidate.Provider, f.Err)
		if errors.Is(err, routing.ErrNotLocal) {
			err = fmt.Errorf("%w: %w", translate.ErrNotLocal, err)
		}
		attempts = append(attempts, translate.Attempt{
			Provider: providerName(f.Candidate.Provider),
			Model:    f.Candidate.Model,
			Err:      err,
		})
	}
	return attempts
}

func providerName(provider string) string {
	switch connection.Provider(provider) {
	case connection.ProviderChatGPT:
		return chatGPTName
	case connection.ProviderOllama:
		return ollamaName
	default:
		return provider
	}
}

func reasonOf(err error) routing.Reason {
	switch {
	case errors.Is(err, routing.ErrNotLocal), errors.Is(err, routing.ErrMeteredBilling),
		errors.Is(err, routing.ErrUnknownBilling):
		return routing.Blocked
	case errors.Is(err, translate.ErrUsageLimit):
		return routing.LimitReached
	case errors.Is(err, translate.ErrUnavailable):
		return routing.Unavailable
	case errors.Is(err, translate.ErrNotRunning), errors.Is(err, translate.ErrInterrupted):
		return routing.ConnectionFailed
	case errors.Is(err, translate.ErrNoModel), errors.Is(err, translate.ErrModelGone):
		return routing.ModelUnavailable
	case errors.Is(err, translate.ErrTimedOut):
		return routing.TimedOut
	case errors.Is(err, translate.ErrSignInRequired), errors.Is(err, translate.ErrNotEnabled),
		errors.Is(err, translate.ErrNotAllowed):
		return routing.AccountRejected
	case errors.Is(err, translate.ErrTextRejected):
		return routing.InvalidRequest
	case errors.Is(err, translate.ErrRefused):
		return routing.Refused
	default:
		return 0
	}
}
