package desktop

import (
	"context"
	"errors"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/keychain"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/translate"
)

const (
	chatGPTName = "ChatGPT"
)

var (
	_ openai.Records = chatGPTRecords{}
	_ openai.Secrets = chatGPTSecrets{}

	_ translate.Generator = chatGPTGenerator{}
	_ modelSource         = chatGPTModels{}
)

type (
	Secrets interface {
		Save(id string, secret []byte) error
		Fetch(id string) ([]byte, error)
		Delete(id string) error
	}

	chatGPTResponses interface {
		Stream(ctx context.Context, req openai.ResponseRequest, onDelta func(openai.ResponseDelta)) (openai.Response, error)
	}

	chatGPTGenerator struct {
		responses chatGPTResponses
	}

	chatGPTModels struct {
		responses *openai.Responses
	}

	chatGPTRecords struct {
		store connection.Store
	}

	chatGPTSecrets struct {
		Secrets
	}
)

func (r chatGPTRecords) Save(ctx context.Context, record openai.Record) error {
	return r.store.Save(ctx, connection.Connection{
		ID:           record.ID,
		Provider:     connection.ProviderChatGPT,
		ExternalID:   record.ExternalID,
		BillingClass: connection.BillingSubscription,
		Label:        record.Label,
		Status:       connectionStatus(record.NeedsSignIn),
		Metadata:     record.Metadata,
	})
}

func (r chatGPTRecords) Fetch(ctx context.Context, id string) (openai.Record, error) {
	c, err := r.store.Fetch(ctx, id)
	if errors.Is(err, connection.ErrNotFound) || (err == nil && c.Provider != connection.ProviderChatGPT) {
		return openai.Record{}, openai.ErrNotFound
	}
	if err != nil {
		return openai.Record{}, err
	}
	return chatGPTRecord(c), nil
}

func (r chatGPTRecords) List(ctx context.Context) ([]openai.Record, error) {
	connections, err := r.store.List(ctx)
	if err != nil {
		return nil, err
	}

	var records []openai.Record
	for _, c := range connections {
		if c.Provider == connection.ProviderChatGPT {
			records = append(records, chatGPTRecord(c))
		}
	}
	return records, nil
}

func (s chatGPTSecrets) Fetch(id string) ([]byte, error) {
	secret, err := s.Secrets.Fetch(id)
	if errors.Is(err, keychain.ErrNotFound) {
		return nil, openai.ErrNotFound
	}
	return secret, err
}

func (g chatGPTGenerator) Generate(ctx context.Context, p translate.Prompt, onDelta func(translate.Delta)) (translate.Result, error) {
	response, err := g.responses.Stream(ctx, openai.ResponseRequest{
		Model:        p.Model,
		ExactModel:   p.ExactModel,
		Instructions: p.Instructions,
		Input:        p.Input,
	}, func(d openai.ResponseDelta) {
		onDelta(translate.Delta{
			Provider: chatGPTName,
			Model:    d.Model,
			Text:     d.Text,
		})
	})
	if err != nil {
		return translate.Result{}, chatGPTFailure(err)
	}
	return translate.Result{
		Text:         response.Text,
		Provider:     chatGPTName,
		Model:        response.Model,
		PromptTokens: response.InputTokens,
	}, nil
}

func (m chatGPTModels) Models(ctx context.Context) (ModelsDTO, error) {
	listed, err := m.responses.Models(ctx)
	if err != nil {
		return ModelsDTO{}, err
	}

	models := ModelsDTO{Models: make([]ModelDTO, 0, len(listed))}
	for _, model := range listed {
		if model.IsDefault {
			models.Selected = model.Slug
		}
		models.Models = append(models.Models, ModelDTO{
			ID:   model.Slug,
			Name: model.Name,
		})
	}
	return models, nil
}

func chatGPTFailure(err error) error {
	return classify(err, []failureClass{
		{
			cause: context.DeadlineExceeded,
			class: translate.ErrTimedOut,
		},
		{
			cause: openai.ErrSignInRequired,
			class: translate.ErrSignInRequired,
		},
		{
			cause: openai.ErrPlanUsageOff,
			class: translate.ErrNotEnabled,
		},
		{
			cause: openai.ErrNotAllowed,
			class: translate.ErrNotAllowed,
		},
		{
			cause: openai.ErrUsageLimit,
			class: translate.ErrUsageLimit,
		},
		{
			cause: openai.ErrUnavailable,
			class: translate.ErrUnavailable,
		},
		{
			cause: openai.ErrNoModel,
			class: translate.ErrUnavailable,
		},
		{
			cause: openai.ErrModelGone,
			class: translate.ErrModelGone,
		},
		{
			cause: openai.ErrUnreadableModels,
			class: translate.ErrUnavailable,
		},
		{
			cause: openai.ErrRefused,
			class: translate.ErrRefused,
		},
		{
			cause: openai.ErrIncomplete,
			class: translate.ErrIncomplete,
		},
		{
			cause: openai.ErrInterrupted,
			class: translate.ErrInterrupted,
		},
	})
}

func chatGPTRecord(c connection.Connection) openai.Record {
	return openai.Record{
		ID:          c.ID,
		ExternalID:  c.ExternalID,
		Label:       c.Label,
		NeedsSignIn: c.Status != connection.StatusConnected,
		Metadata:    c.Metadata,
	}
}

func connectionStatus(needsSignIn bool) connection.Status {
	if needsSignIn {
		return connection.StatusNeedsSignIn
	}
	return connection.StatusConnected
}
