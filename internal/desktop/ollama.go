package desktop

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/ollama"
	"github.com/fascari/personal-translator/internal/settings"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	ollamaName = "Ollama"
	ollamaID   = "ollama"

	statusNotRunning = "not_running"
)

var (
	_ translate.Generator = ollamaGenerator{}
	_ ollamaConnections   = ollamaAccess{}
	_ modelSource         = ollamaAccess{}
)

type (
	ollamaAccess struct {
		preferences    settings.Store
		connections    connection.Store
		defaultAddress string
	}

	ollamaGenerator struct {
		access ollamaAccess
	}
)

func (a ollamaAccess) host(ctx context.Context) (ollama.Host, error) {
	preferences, err := a.preferences.Preferences(ctx)
	if err != nil {
		return ollama.Host{}, fmt.Errorf("reading the Ollama address: %w", err)
	}
	return ollama.ParseHost(cmp.Or(preferences.OllamaAddress, a.defaultAddress))
}

func (a ollamaAccess) IsConnected(ctx context.Context) (bool, error) {
	_, err := a.connections.FetchByProvider(ctx, connection.ProviderOllama)
	if errors.Is(err, connection.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (a ollamaAccess) List(ctx context.Context) ([]ConnectionDTO, error) {
	isConnected, err := a.IsConnected(ctx)
	if err != nil || !isConnected {
		return nil, err
	}
	host, err := a.host(ctx)
	if err != nil && !errors.Is(err, ollama.ErrInvalidHost) {
		return nil, err
	}

	status := string(connection.StatusConnected)
	if _, err := ollama.New(ollama.Options{Host: host}).Version(ctx); err != nil {
		status = statusNotRunning
	}
	return []ConnectionDTO{newOllamaConnection(host, status)}, nil
}

func (a ollamaAccess) Models(ctx context.Context) (ModelsDTO, error) {
	host, err := a.host(ctx)
	if err != nil {
		return ModelsDTO{}, err
	}
	listed, err := ollama.New(ollama.Options{Host: host}).Models(ctx)
	if err != nil {
		return ModelsDTO{}, err
	}

	models := ModelsDTO{Models: make([]ModelDTO, 0, len(listed))}
	for _, m := range listed {
		if m.IsDefault {
			models.Selected = m.Name
		}
		models.Models = append(models.Models, ModelDTO{
			ID:   m.Name,
			Name: m.Name,
		})
	}
	return models, nil
}

func (g ollamaGenerator) Generate(ctx context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	host, err := g.access.host(ctx)
	if err != nil {
		return translate.Result{}, ollamaFailure(err)
	}
	if p.LocalOnly && !host.IsLocal() {
		return translate.Result{}, fmt.Errorf("using Ollama at %s: %w", host, translate.ErrNotLocal)
	}
	response, err := ollama.New(ollama.Options{Host: host}).Stream(ctx, ollama.ChatRequest{
		Model:        p.Model,
		ExactModel:   p.ExactModel,
		Instructions: p.Instructions,
		Input:        p.Input,
	}, func(d ollama.ChatDelta) {
		onDelta(translate.Delta{
			Provider: ollamaName,
			Model:    d.Model,
			Text:     d.Text,
		})
	})
	if err != nil {
		return translate.Result{}, ollamaFailure(err)
	}
	return translate.Result{
		Text:         response.Text,
		Provider:     ollamaName,
		Model:        response.Model,
		PromptTokens: response.PromptTokens,
	}, nil
}

// ollamaFailure looks for a stopped server first, because a lookup that got no
// answer in time also carries a deadline.
func ollamaFailure(err error) error {
	return classify(err, []failureClass{
		{
			cause: ollama.ErrNotRunning,
			class: translate.ErrNotRunning,
		},
		{
			cause: ollama.ErrInvalidHost,
			class: translate.ErrNotRunning,
		},
		{
			cause: ollama.ErrUnreadable,
			class: translate.ErrNotRunning,
		},
		{
			cause: context.DeadlineExceeded,
			class: translate.ErrTimedOut,
		},
		{
			cause: ollama.ErrNoModel,
			class: translate.ErrNoModel,
		},
		{
			cause: ollama.ErrModelGone,
			class: translate.ErrModelGone,
		},
		{
			cause: ollama.ErrRequestRejected,
			class: translate.ErrTextRejected,
		},
		{
			cause: ollama.ErrUnavailable,
			class: translate.ErrUnavailable,
		},
		{
			cause: ollama.ErrFailed,
			class: translate.ErrInterrupted,
		},
		{
			cause: ollama.ErrIncomplete,
			class: translate.ErrIncomplete,
		},
		{
			cause: ollama.ErrInterrupted,
			class: translate.ErrInterrupted,
		},
	})
}

func newOllamaConnection(host ollama.Host, status string) ConnectionDTO {
	return ConnectionDTO{
		ID:       ollamaID,
		Provider: string(connection.ProviderOllama),
		Label:    host.String(),
		Status:   status,
	}
}
