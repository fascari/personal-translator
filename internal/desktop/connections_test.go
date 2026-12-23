package desktop

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/openai"
)

//go:embed testdata/connections.json
var connectionsGolden []byte

type fakeChatGPT struct {
	accounts     []openai.Account
	signedIn     openai.Account
	signInErr    error
	storageErr   error
	acknowledged []string
	cancelled    int
}

func (f *fakeChatGPT) SignIn(context.Context) (openai.Account, error) {
	return f.signedIn, f.signInErr
}

func (f *fakeChatGPT) CancelSignIn() {
	f.cancelled++
}

func (f *fakeChatGPT) List(context.Context) ([]openai.Account, error) {
	return f.accounts, f.storageErr
}

func (f *fakeChatGPT) AcknowledgeWelcome(_ context.Context, connectionID string) error {
	f.acknowledged = append(f.acknowledged, connectionID)
	return f.storageErr
}

func newService(chatgpt *fakeChatGPT) (*ConnectionsService, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	return NewConnectionsService(chatgpt, chatgpt, slog.New(slog.NewTextHandler(logs, nil))), logs
}

func accountsForGolden() []openai.Account {
	return []openai.Account{
		{
			ConnectionID:     "CONN001",
			Label:            "ana@example.com",
			Email:            "ana@example.com",
			PlanUsageEnabled: true,
			WelcomePending:   true,
		},
		{
			ConnectionID:     "CONN002",
			Label:            "bia@example.com",
			Email:            "bia@example.com",
			PlanUsageEnabled: false,
		},
		{
			ConnectionID:     "CONN003",
			Label:            "caio@example.com",
			Email:            "caio@example.com",
			PlanUsageEnabled: true,
			NeedsSignIn:      true,
		},
	}
}

func TestConnectionsService_List_ShouldSendOnlyStatusToTheFrontend(t *testing.T) {
	svc, _ := newService(&fakeChatGPT{accounts: accountsForGolden()})

	got, err := svc.List(t.Context())
	require.NoError(t, err)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)

	require.JSONEq(t, string(connectionsGolden), string(encoded))
	for _, word := range []string{"token", "secret", "client", "subject"} {
		require.NotContains(t, strings.ToLower(string(encoded)), word)
	}
}

func TestConnectionsService_List_ShouldReturnAnEmptyListBeforeAnySignIn(t *testing.T) {
	svc, _ := newService(&fakeChatGPT{})

	got, err := svc.List(t.Context())
	require.NoError(t, err)
	encoded, err := json.Marshal(got)
	require.NoError(t, err)

	require.JSONEq(t, `[]`, string(encoded))
}

func TestConnectionsService_ConnectChatGPT_ShouldReturnTheConnectedAccount(t *testing.T) {
	account := accountsForGolden()[0]
	svc, _ := newService(&fakeChatGPT{signedIn: account})

	got, err := svc.ConnectChatGPT(t.Context())

	require.NoError(t, err)
	require.Equal(t, SignInResult{
		Connection: &ConnectionDTO{
			ID:       "CONN001",
			Provider: "chatgpt",
			Label:    "ana@example.com",
			Status:   "connected",
			ChatGPT: &ChatGPTDTO{
				PlanUsage:      "enabled",
				WelcomePending: true,
			},
		},
	}, got)
}

func TestConnectionsService_ConnectChatGPT_ShouldExplainAFailure(t *testing.T) {
	const detail = "discovering https://auth.example.com"

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "should explain denied access",
			err:  fmt.Errorf("callback: %w", openai.ErrAccessDenied),
			want: "Access was not allowed in the browser. Choose Continue with ChatGPT to try again.",
		},
		{
			name: "should explain a timeout",
			err:  fmt.Errorf("waiting: %w", openai.ErrSignInTimedOut),
			want: "The sign-in took too long and was closed. Try again.",
		},
		{
			name: "should explain a sign-in already open",
			err:  openai.ErrSignInInProgress,
			want: "A sign-in is already open. Finish it in your browser, or wait for it to time out.",
		},
		{
			name: "should explain a different account",
			err:  openai.ErrAccountMismatch,
			want: "This is a different ChatGPT account from the one connected here.",
		},
		{
			name: "should not blame the user for a slow server",
			err:  fmt.Errorf("discovering: %w", context.DeadlineExceeded),
			want: "Sign-in could not be completed. Try again.",
		},
		{
			name: "should give a generic message for anything else",
			err:  errors.New(detail),
			want: "Sign-in could not be completed. Try again.",
		},
		{
			name: "should not pass on the text of a rejected ID token",
			err:  fmt.Errorf("%w: %s", openai.ErrInvalidIDToken, detail),
			want: "Sign-in could not be completed. Try again.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, logs := newService(&fakeChatGPT{signInErr: tt.err})

			_, err := svc.ConnectChatGPT(t.Context())

			require.EqualError(t, err, tt.want)
			require.Contains(t, logs.String(), "level=WARN")
			require.Contains(t, logs.String(), "error=")
		})
	}
}

func TestConnectionsService_AcknowledgeChatGPTWelcome_ShouldPassTheConnectionOn(t *testing.T) {
	chatgpt := &fakeChatGPT{}
	svc, _ := newService(chatgpt)

	require.NoError(t, svc.AcknowledgeChatGPTWelcome(t.Context(), "CONN001"))

	require.Equal(t, []string{"CONN001"}, chatgpt.acknowledged)
}

func TestConnectionsService_ConnectChatGPT_ShouldSayThatTheUserCancelled(t *testing.T) {
	svc, logs := newService(&fakeChatGPT{signInErr: fmt.Errorf("waiting: %w", openai.ErrSignInCancelled)})

	got, err := svc.ConnectChatGPT(t.Context())

	require.NoError(t, err)
	require.Equal(t, SignInResult{Cancelled: true}, got)
	require.Empty(t, logs.String())
}

func TestConnectionsService_CancelChatGPT_ShouldCancelTheSignIn(t *testing.T) {
	chatgpt := &fakeChatGPT{}
	svc, _ := newService(chatgpt)

	svc.CancelChatGPT()

	require.Equal(t, 1, chatgpt.cancelled)
}

func TestConnectionsService_ShouldLogAStorageErrorAndHideItFromTheUser(t *testing.T) {
	svc, logs := newService(&fakeChatGPT{storageErr: errors.New("database is locked")})

	_, listErr := svc.List(t.Context())
	listLog := logs.String()
	logs.Reset()
	ackErr := svc.AcknowledgeChatGPTWelcome(t.Context(), "CONN001")

	require.EqualError(t, listErr, "The connections could not be read.")
	require.EqualError(t, ackErr, "That could not be saved.")
	require.Contains(t, listLog, "database is locked")
	require.Contains(t, logs.String(), "database is locked")
	require.Contains(t, logs.String(), "CONN001")
}
