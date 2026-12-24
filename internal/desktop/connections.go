package desktop

import (
	"context"
	"errors"
	"log/slog"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/openai"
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

	ConnectionDTO struct {
		ID       string      `json:"id"`
		Provider string      `json:"provider"`
		Label    string      `json:"label"`
		Status   string      `json:"status"`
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
		Logger        *slog.Logger
		IsDevelopment func() bool
	}

	ConnectionsService struct {
		signIn        chatGPTSignIn
		session       chatGPTSession
		accounts      chatGPTAccounts
		logger        *slog.Logger
		isDevelopment func() bool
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
		logger:        opts.Logger,
		isDevelopment: opts.IsDevelopment,
	}
}

func (s *ConnectionsService) List(ctx context.Context) ([]ConnectionDTO, error) {
	accounts, err := s.accounts.List(ctx)
	if err != nil {
		s.logger.Error("list connections", "error", err)
		return nil, userMessage("The connections could not be read.")
	}

	connections := make([]ConnectionDTO, 0, len(accounts))
	for _, account := range accounts {
		connections = append(connections, chatGPTConnection(account))
	}
	return connections, nil
}

func (s *ConnectionsService) ConnectChatGPT(ctx context.Context) (SignInResult, error) {
	account, err := s.signIn.SignIn(ctx)
	return s.signInResult(account, err)
}

func (s *ConnectionsService) EnableChatGPTPlanUsage(ctx context.Context) (SignInResult, error) {
	account, err := s.signIn.EnablePlanUsage(ctx)
	return s.signInResult(account, err)
}

func (s *ConnectionsService) signInResult(account openai.Account, err error) (SignInResult, error) {
	if errors.Is(err, openai.ErrSignInCancelled) {
		return SignInResult{Cancelled: true}, nil
	}
	if err != nil {
		message := chatGPTSignInMessage(err)
		s.logger.Warn("chatgpt sign-in did not complete", s.failureAttrs(message, err)...)
		return SignInResult{}, message
	}
	connected := chatGPTConnection(account)
	return SignInResult{Connection: &connected}, nil
}

func (s *ConnectionsService) CancelChatGPT() {
	s.signIn.CancelSignIn()
}

func (s *ConnectionsService) SignOutChatGPT(ctx context.Context, connectionID string) (SignOutResult, error) {
	err := s.session.SignOut(ctx, connectionID)
	if errors.Is(err, openai.ErrNotRevoked) {
		s.logger.Warn("chatgpt sign-out did not complete", s.failureAttrs("The revocation was not confirmed.", err)...)
		return SignOutResult{Revoked: false}, nil
	}
	if err != nil {
		message := userMessage("Sign-out could not be completed. Try again.")
		s.logger.Error("chatgpt sign-out did not complete", s.failureAttrs(message, err)...)
		return SignOutResult{}, message
	}
	return SignOutResult{Revoked: true}, nil
}

func (s *ConnectionsService) AcknowledgeChatGPTWelcome(ctx context.Context, connectionID string) error {
	if err := s.session.AcknowledgeWelcome(ctx, connectionID); err != nil {
		s.logger.Error("acknowledge chatgpt welcome", "connection", connectionID, "error", err)
		return userMessage("That could not be saved.")
	}
	return nil
}

// failureAttrs keeps the error for development, because it holds the request id of OpenAI.
func (s *ConnectionsService) failureAttrs(reason userMessage, err error) []any {
	attrs := []any{"reason", string(reason)}
	if s.isDevelopment() {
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
