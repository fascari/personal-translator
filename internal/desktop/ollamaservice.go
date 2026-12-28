package desktop

import (
	"context"
	"errors"
	"log/slog"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/ollama"
)

type (
	OllamaOptions struct {
		Access        ollamaAccess
		Logger        *slog.Logger
		IsDevelopment func() bool
		Changed       func()
	}

	OllamaService struct {
		access        ollamaAccess
		logger        *slog.Logger
		isDevelopment func() bool
		changed       func()
	}
)

func NewOllamaService(opts OllamaOptions) *OllamaService {
	return &OllamaService{
		access:        opts.Access,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
		changed:       opts.Changed,
	}
}

func (s *OllamaService) Connect(ctx context.Context) error {
	host, err := s.access.host(ctx)
	if errors.Is(err, ollama.ErrInvalidHost) {
		return userMessage("The Ollama address is not valid. Change it in Settings.")
	}
	if err != nil {
		s.logger.Error("read the ollama address", "error", err)
		return userMessage("Ollama could not be connected. Try again.")
	}
	if _, err := ollama.New(ollama.Options{Host: host}).Version(ctx); err != nil {
		message := userMessage("Ollama isn't running at " + host.String() + ". Open Ollama and try again.")
		s.logger.Warn("ollama was not detected", failureAttrs(s.isDevelopment, message, err)...)
		return message
	}

	err = s.access.connections.Save(ctx, connection.Connection{
		ID:           ollamaID,
		Provider:     connection.ProviderOllama,
		ExternalID:   ollamaID,
		BillingClass: connection.BillingLocal,
		Label:        ollamaName,
		Status:       connection.StatusConnected,
		Metadata:     []byte(`{}`),
	})
	if err != nil {
		s.logger.Error("save the ollama connection", "error", err)
		return userMessage("Ollama could not be connected. Try again.")
	}
	defer s.changed()
	if err := s.access.preferences.ActivateIfNone(ctx, string(connection.ProviderOllama)); err != nil {
		s.logger.Error("activate ollama", "error", err)
		return userMessage("Ollama is connected, but it could not be selected. Try again.")
	}
	return nil
}

// Disconnect clears the choice first, because a failure after that still leaves
// a connection that the user can choose or disconnect again.
func (s *OllamaService) Disconnect(ctx context.Context) error {
	if err := s.access.preferences.Deactivate(ctx, string(connection.ProviderOllama)); err != nil {
		s.logger.Error("deactivate ollama", "error", err)
		return userMessage("Ollama could not be disconnected. Try again.")
	}
	defer s.changed()
	if err := s.access.connections.Delete(ctx, ollamaID); err != nil {
		s.logger.Error("delete the ollama connection", "error", err)
		return userMessage("Ollama could not be disconnected. Try again.")
	}
	return nil
}
