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

type userMessage string

type chatGPTSignIn interface {
	SignIn(ctx context.Context) (openai.Account, error)
	CancelSignIn()
}

type chatGPTAccounts interface {
	List(ctx context.Context) ([]openai.Account, error)
	AcknowledgeWelcome(ctx context.Context, connectionID string) error
}

type ConnectionDTO struct {
	ID       string      `json:"id"`
	Provider string      `json:"provider"`
	Label    string      `json:"label"`
	Status   string      `json:"status"`
	ChatGPT  *ChatGPTDTO `json:"chatgpt,omitempty"`
}

type ChatGPTDTO struct {
	PlanUsage      string `json:"planUsage"`
	WelcomePending bool   `json:"welcomePending"`
}

type SignInResult struct {
	Cancelled  bool           `json:"cancelled"`
	Connection *ConnectionDTO `json:"connection,omitempty"`
}

type ConnectionsService struct {
	signIn   chatGPTSignIn
	accounts chatGPTAccounts
	logger   *slog.Logger
}

func (m userMessage) Error() string {
	return string(m)
}

func NewConnectionsService(signIn chatGPTSignIn, accounts chatGPTAccounts, logger *slog.Logger) *ConnectionsService {
	return &ConnectionsService{
		signIn:   signIn,
		accounts: accounts,
		logger:   logger,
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
	if errors.Is(err, openai.ErrSignInCancelled) {
		return SignInResult{Cancelled: true}, nil
	}
	if err != nil {
		message := chatGPTSignInMessage(err)
		s.logger.Warn("chatgpt sign-in did not complete", "error", err)
		return SignInResult{}, message
	}
	connected := chatGPTConnection(account)
	return SignInResult{Connection: &connected}, nil
}

func (s *ConnectionsService) CancelChatGPT() {
	s.signIn.CancelSignIn()
}

func (s *ConnectionsService) AcknowledgeChatGPTWelcome(ctx context.Context, connectionID string) error {
	if err := s.accounts.AcknowledgeWelcome(ctx, connectionID); err != nil {
		s.logger.Error("acknowledge chatgpt welcome", "connection", connectionID, "error", err)
		return userMessage("That could not be saved.")
	}
	return nil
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
