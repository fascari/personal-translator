package desktop

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/openai"
	"github.com/fascari/personal-translator/internal/settings"
)

const (
	planUsageEnabled  = "enabled"
	planUsageDisabled = "disabled"
)

type (
	userMessage string

	chatGPTSignIn interface {
		SignIn(ctx context.Context) (openai.Account, error)
		EnablePlanUsage(ctx context.Context) (openai.Account, error)
		CancelSignIn()
	}

	chatGPTSession interface {
		SignOut(ctx context.Context, connectionID string) error
		AcknowledgeWelcome(ctx context.Context, connectionID string) error
	}

	chatGPTAccounts interface {
		List(ctx context.Context) ([]openai.Account, error)
	}

	ollamaConnections interface {
		List(ctx context.Context) ([]ConnectionDTO, error)
		IsConnected(ctx context.Context) (bool, error)
	}

	providerChoice interface {
		Preferences(ctx context.Context) (settings.Preferences, error)
		SaveActiveProvider(ctx context.Context, provider string) error
		ActivateIfNone(ctx context.Context, provider string) error
		Deactivate(ctx context.Context, provider string) error
	}

	ConnectionDTO struct {
		ID       string      `json:"id"`
		Provider string      `json:"provider"`
		Label    string      `json:"label"`
		Status   string      `json:"status"`
		Active   bool        `json:"active"`
		ChatGPT  *ChatGPTDTO `json:"chatgpt,omitempty"`
	}

	ChatGPTDTO struct {
		PlanUsage      string `json:"planUsage"`
		WelcomePending bool   `json:"welcomePending"`
	}

	SignInResult struct {
		Cancelled  bool           `json:"cancelled"`
		Connection *ConnectionDTO `json:"connection,omitempty"`
	}

	SignOutResult struct {
		Revoked bool `json:"revoked"`
	}

	ConnectionsOptions struct {
		SignIn        chatGPTSignIn
		Session       chatGPTSession
		Accounts      chatGPTAccounts
		Ollama        ollamaConnections
		Choice        providerChoice
		Logger        *slog.Logger
		IsDevelopment func() bool
		Changed       func()
	}

	ConnectionsService struct {
		signIn        chatGPTSignIn
		session       chatGPTSession
		accounts      chatGPTAccounts
		ollama        ollamaConnections
		choice        providerChoice
		logger        *slog.Logger
		isDevelopment func() bool
		changed       func()
	}
)

func (m userMessage) Error() string {
	return string(m)
}

func NewConnectionsService(opts ConnectionsOptions) *ConnectionsService {
	return &ConnectionsService{
		signIn:        opts.SignIn,
		session:       opts.Session,
		accounts:      opts.Accounts,
		ollama:        opts.Ollama,
		choice:        opts.Choice,
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
		changed:       opts.Changed,
	}
}

func (s *ConnectionsService) List(ctx context.Context) ([]ConnectionDTO, error) {
	connections, err := s.connected(ctx)
	if err != nil {
		s.logger.Error("list connections", "error", err)
		return nil, userMessage("The connections could not be read.")
	}
	return connections, nil
}

func (s *ConnectionsService) Use(ctx context.Context, provider string) error {
	isConnected, err := s.isConnected(ctx, connection.Provider(provider))
	if err != nil {
		s.logger.Error("choose a provider", "provider", provider, "error", err)
		return userMessage("The provider could not be changed. Try again.")
	}
	if !isConnected {
		return userMessage("Connect this provider before using it.")
	}
	if err := s.choice.SaveActiveProvider(ctx, provider); err != nil {
		s.logger.Error("choose a provider", "provider", provider, "error", err)
		return userMessage("The provider could not be changed. Try again.")
	}
	s.changed()
	return nil
}

// isConnected reads only what is saved, so a silent Ollama address never delays a switch to ChatGPT.
func (s *ConnectionsService) isConnected(ctx context.Context, provider connection.Provider) (bool, error) {
	switch provider {
	case connection.ProviderChatGPT:
		accounts, err := s.accounts.List(ctx)
		return len(accounts) > 0, err
	case connection.ProviderOllama:
		return s.ollama.IsConnected(ctx)
	default:
		return false, nil
	}
}

func (s *ConnectionsService) connected(ctx context.Context) ([]ConnectionDTO, error) {
	accounts, err := s.accounts.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the ChatGPT accounts: %w", err)
	}
	local, err := s.ollama.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the Ollama connection: %w", err)
	}
	preferences, err := s.choice.Preferences(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the active provider: %w", err)
	}

	connections := make([]ConnectionDTO, 0, len(accounts)+len(local))
	for _, account := range accounts {
		connections = append(connections, chatGPTConnection(account))
	}
	connections = append(connections, local...)
	for i := range connections {
		connections[i].Active = connections[i].Provider == preferences.ActiveProvider
	}
	return connections, nil
}

func (s *ConnectionsService) ConnectChatGPT(ctx context.Context) (SignInResult, error) {
	account, err := s.signIn.SignIn(ctx)
	return s.signInResult(ctx, account, err)
}

func (s *ConnectionsService) EnableChatGPTPlanUsage(ctx context.Context) (SignInResult, error) {
	account, err := s.signIn.EnablePlanUsage(ctx)
	return s.signInResult(ctx, account, err)
}

func (s *ConnectionsService) signInResult(ctx context.Context, account openai.Account, err error) (SignInResult, error) {
	if errors.Is(err, openai.ErrSignInCancelled) {
		return SignInResult{Cancelled: true}, nil
	}
	if err != nil {
		message := chatGPTSignInMessage(err)
		s.logger.Warn("chatgpt sign-in did not complete", failureAttrs(s.isDevelopment, message, err)...)
		return SignInResult{}, message
	}
	defer s.changed()
	connected := chatGPTConnection(account)
	connected.Active = s.activateChatGPT(ctx)
	return SignInResult{Connection: &connected}, nil
}

// activateChatGPT outlives the call, because the account is already saved and
// would otherwise stay connected without being chosen.
func (s *ConnectionsService) activateChatGPT(ctx context.Context) bool {
	ctx = context.WithoutCancel(ctx)
	if err := s.choice.ActivateIfNone(ctx, string(connection.ProviderChatGPT)); err != nil {
		s.logger.Error("activate chatgpt", "error", err)
		return false
	}
	preferences, err := s.choice.Preferences(ctx)
	if err != nil {
		s.logger.Error("read the active provider", "error", err)
		return false
	}
	return preferences.ActiveProvider == string(connection.ProviderChatGPT)
}

func (s *ConnectionsService) CancelChatGPT() {
	s.signIn.CancelSignIn()
}

func (s *ConnectionsService) SignOutChatGPT(ctx context.Context, connectionID string) (SignOutResult, error) {
	err := s.session.SignOut(ctx, connectionID)
	isRevoked := err == nil
	if err != nil && !errors.Is(err, openai.ErrNotRevoked) {
		message := userMessage("Sign-out could not be completed. Try again.")
		s.logger.Error("chatgpt sign-out did not complete", failureAttrs(s.isDevelopment, message, err)...)
		return SignOutResult{}, message
	}
	if !isRevoked {
		s.logger.Warn("chatgpt sign-out did not complete", failureAttrs(s.isDevelopment, "The revocation was not confirmed.", err)...)
	}

	defer s.changed()
	if err := s.choice.Deactivate(context.WithoutCancel(ctx), string(connection.ProviderChatGPT)); err != nil {
		s.logger.Error("deactivate chatgpt", "error", err)
		return SignOutResult{}, userMessage("You are signed out, but ChatGPT is still selected. Choose what translates your text again.")
	}
	return SignOutResult{Revoked: isRevoked}, nil
}

func (s *ConnectionsService) AcknowledgeChatGPTWelcome(ctx context.Context, connectionID string) error {
	if err := s.session.AcknowledgeWelcome(ctx, connectionID); err != nil {
		s.logger.Error("acknowledge chatgpt welcome", "connection", connectionID, "error", err)
		return userMessage("That could not be saved.")
	}
	return nil
}

// failureAttrs keeps the error for development, because it can hold a status or a request id.
func failureAttrs(isDevelopment func() bool, reason userMessage, err error) []any {
	attrs := []any{"reason", string(reason)}
	if isDevelopment() {
		attrs = append(attrs, "error", err)
	}
	return attrs
}

func chatGPTConnection(account openai.Account) ConnectionDTO {
	planUsage := planUsageDisabled
	if account.PlanUsageEnabled {
		planUsage = planUsageEnabled
	}
	return ConnectionDTO{
		ID:       account.ConnectionID,
		Provider: string(connection.ProviderChatGPT),
		Label:    account.Label,
		Status:   string(connectionStatus(account.NeedsSignIn)),
		ChatGPT: &ChatGPTDTO{
			PlanUsage:      planUsage,
			WelcomePending: account.WelcomePending,
		},
	}
}

func chatGPTSignInMessage(err error) userMessage {
	switch {
	case errors.Is(err, openai.ErrAccessDenied):
		return "Access was not allowed in the browser. Choose Continue with ChatGPT to try again."
	case errors.Is(err, openai.ErrSignInTimedOut):
		return "The sign-in took too long and was closed. Try again."
	case errors.Is(err, openai.ErrSignInInProgress):
		return "A sign-in is already open. Finish it in your browser, or wait for it to time out."
	case errors.Is(err, openai.ErrAccountMismatch):
		return "This is a different ChatGPT account from the one connected here."
	default:
		return "Sign-in could not be completed. Try again."
	}
}
