package desktop

import (
	"bytes"
	"cmp"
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
	"github.com/fascari/personal-translator/internal/settings"
)

var (
	//go:embed testdata/connections.json
	connectionsGolden []byte
)

type (
	fakeChatGPT struct {
		accounts     []openai.Account
		signedIn     openai.Account
		enabled      openai.Account
		signInErr    error
		storageErr   error
		signOutErr   error
		signedOut    []string
		acknowledged []string
		cancelled    int
	}

	fakeOllama struct {
		listed []ConnectionDTO
		err    error
	}

	fakeChoice struct {
		active  string
		readErr error
		saveErr error
	}

	serviceHarness struct {
		service *ConnectionsService
		choice  *fakeChoice
		logs    *bytes.Buffer
		changes int
	}
)

func (f fakeOllama) List(context.Context) ([]ConnectionDTO, error) {
	return f.listed, f.err
}

func (f fakeOllama) IsConnected(context.Context) (bool, error) {
	return len(f.listed) > 0, f.err
}

func (f *fakeChoice) Preferences(ctx context.Context) (settings.Preferences, error) {
	return settings.Preferences{ActiveProvider: f.active}, cmp.Or(ctx.Err(), f.readErr)
}

func (f *fakeChoice) SaveActiveProvider(ctx context.Context, provider string) error {
	err := cmp.Or(ctx.Err(), f.saveErr)
	if err == nil {
		f.active = provider
	}
	return err
}

func (f *fakeChoice) ActivateIfNone(ctx context.Context, provider string) error {
	if f.active != "" {
		return f.saveErr
	}
	return f.SaveActiveProvider(ctx, provider)
}

func (f *fakeChoice) Deactivate(ctx context.Context, provider string) error {
	if f.active != provider {
		return f.saveErr
	}
	return f.SaveActiveProvider(ctx, "")
}

func (f *fakeChatGPT) SignIn(context.Context) (openai.Account, error) {
	return f.signedIn, f.signInErr
}

func (f *fakeChatGPT) EnablePlanUsage(context.Context) (openai.Account, error) {
	return f.enabled, f.signInErr
}

func (f *fakeChatGPT) CancelSignIn() {
	f.cancelled++
}

func (f *fakeChatGPT) SignOut(_ context.Context, connectionID string) error {
	f.signedOut = append(f.signedOut, connectionID)
	return f.signOutErr
}

func (f *fakeChatGPT) List(context.Context) ([]openai.Account, error) {
	return f.accounts, f.storageErr
}

func (f *fakeChatGPT) AcknowledgeWelcome(_ context.Context, connectionID string) error {
	f.acknowledged = append(f.acknowledged, connectionID)
	return f.storageErr
}

func newService(chatgpt *fakeChatGPT) (*ConnectionsService, *bytes.Buffer) {
	h := newServiceHarness(chatgpt, fakeOllama{}, true)
	return h.service, h.logs
}

func newServiceIn(chatgpt *fakeChatGPT, development bool) (*ConnectionsService, *bytes.Buffer) {
	h := newServiceHarness(chatgpt, fakeOllama{}, development)
	return h.service, h.logs
}

func newServiceHarness(chatgpt *fakeChatGPT, local fakeOllama, development bool) *serviceHarness {
	h := &serviceHarness{
		choice: &fakeChoice{},
		logs:   &bytes.Buffer{},
	}
	h.service = NewConnectionsService(ConnectionsOptions{
		SignIn:   chatgpt,
		Session:  chatgpt,
		Accounts: chatgpt,
		Ollama:   local,
		Choice:   h.choice,
		Logger:   slog.New(slog.NewTextHandler(h.logs, nil)),
		IsDevelopment: func() bool {
			return development
		},
		Changed: func() {
			h.changes++
		},
	})
	return h
}

func stoppedOllama() ConnectionDTO {
	return ConnectionDTO{
		ID:       "ollama",
		Provider: "ollama",
		Label:    "http://127.0.0.1:11434",
		Status:   "not_running",
	}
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
	h := newServiceHarness(
		&fakeChatGPT{accounts: accountsForGolden()},
		fakeOllama{listed: []ConnectionDTO{stoppedOllama()}},
		true,
	)
	h.choice.active = "chatgpt"

	got, err := h.service.List(t.Context())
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
			Active:   true,
			ChatGPT: &ChatGPTDTO{
				PlanUsage:      "enabled",
				WelcomePending: true,
			},
		},
	}, got)
}

func TestConnectionsService_EnableChatGPTPlanUsage_ShouldReturnTheAccountWithItsNewState(t *testing.T) {
	svc, _ := newService(&fakeChatGPT{
		signedIn: accountsForGolden()[1],
		enabled:  accountsForGolden()[0],
	})

	got, err := svc.EnableChatGPTPlanUsage(t.Context())

	require.NoError(t, err)
	require.Equal(t, SignInResult{
		Connection: &ConnectionDTO{
			ID:       "CONN001",
			Provider: "chatgpt",
			Label:    "ana@example.com",
			Status:   "connected",
			Active:   true,
			ChatGPT: &ChatGPTDTO{
				PlanUsage:      "enabled",
				WelcomePending: true,
			},
		},
	}, got)
}

func TestConnectionsService_EnableChatGPTPlanUsage_ShouldExplainDeniedAccess(t *testing.T) {
	svc, _ := newService(&fakeChatGPT{signInErr: openai.ErrAccessDenied})

	_, err := svc.EnableChatGPTPlanUsage(t.Context())

	require.EqualError(t, err, "Access was not allowed in the browser. Choose Continue with ChatGPT to try again.")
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

func TestConnectionsService_SignOutChatGPT_ShouldTellWhetherTheSessionWasRevoked(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		want    SignOutResult
		wantErr string
		wantLog string
	}{
		{
			name: "should say that the session was revoked",
			want: SignOutResult{Revoked: true},
		},
		{
			name:    "should say that the revocation was not confirmed",
			err:     fmt.Errorf("signing out: %w", openai.ErrNotRevoked),
			want:    SignOutResult{Revoked: false},
			wantLog: "level=WARN",
		},
		{
			name:    "should hide the cause of a failed sign-out",
			err:     errors.New("the keychain is locked"),
			wantErr: "Sign-out could not be completed. Try again.",
			wantLog: "the keychain is locked",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chatgpt := &fakeChatGPT{signOutErr: tt.err}
			svc, logs := newService(chatgpt)

			got, err := svc.SignOutChatGPT(t.Context(), "CONN001")

			var message string
			if err != nil {
				message = err.Error()
			}
			require.Equal(t, tt.wantErr, message)
			require.Equal(t, tt.want, got)
			require.Equal(t, []string{"CONN001"}, chatgpt.signedOut)
			require.Contains(t, logs.String(), tt.wantLog)
			require.Equal(t, tt.wantLog == "", logs.String() == "")
		})
	}
}

func TestConnectionsService_ShouldKeepDiagnosticsOutOfAReleaseLog(t *testing.T) {
	failure := openai.ResponseError{
		Status:    502,
		Code:      "server_error",
		RequestID: "req_001",
	}
	svc, logs := newServiceIn(&fakeChatGPT{
		signInErr:  failure,
		signOutErr: fmt.Errorf("%w: %w", openai.ErrNotRevoked, failure),
	}, false)

	_, signInErr := svc.ConnectChatGPT(t.Context())
	_, signOutErr := svc.SignOutChatGPT(t.Context(), "CONN001")

	require.Error(t, signInErr)
	require.NoError(t, signOutErr)
	require.Contains(t, logs.String(), "chatgpt sign-in did not complete")
	require.Contains(t, logs.String(), "chatgpt sign-out did not complete")
	for _, diagnostic := range []string{"answered 502", "server_error", "req_001"} {
		require.NotContains(t, logs.String(), diagnostic)
	}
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

func TestConnectionsService_List_ShouldFailWhenAnyPartCannotBeRead(t *testing.T) {
	cause := errors.New("database is locked")
	tests := []struct {
		name    string
		ollama  fakeOllama
		readErr error
	}{
		{
			name:   "should fail without the Ollama connection",
			ollama: fakeOllama{err: cause},
		},
		{
			name:    "should fail without the active provider",
			readErr: cause,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newServiceHarness(&fakeChatGPT{accounts: accountsForGolden()}, tt.ollama, true)
			h.choice.readErr = tt.readErr

			_, err := h.service.List(t.Context())

			require.EqualError(t, err, "The connections could not be read.")
			require.Contains(t, h.logs.String(), "database is locked")
		})
	}
}

func TestConnectionsService_Use_ShouldSwitchOnlyToAConnectedProvider(t *testing.T) {
	tests := []struct {
		name        string
		provider    string
		saveErr     error
		wantErr     string
		wantActive  string
		wantChanges int
	}{
		{
			name:        "should switch to a connected provider",
			provider:    "ollama",
			wantActive:  "ollama",
			wantChanges: 1,
		},
		{
			name:       "should refuse a provider that is not connected",
			provider:   "chatgpt",
			wantErr:    "Connect this provider before using it.",
			wantActive: "previous",
		},
		{
			name:       "should keep the last choice when the new one is not saved",
			provider:   "ollama",
			saveErr:    errors.New("database is locked"),
			wantErr:    "The provider could not be changed. Try again.",
			wantActive: "previous",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newServiceHarness(&fakeChatGPT{}, fakeOllama{listed: []ConnectionDTO{stoppedOllama()}}, true)
			h.choice.active = "previous"
			h.choice.saveErr = tt.saveErr

			err := h.service.Use(t.Context(), tt.provider)

			var message string
			if err != nil {
				message = err.Error()
			}
			require.Equal(t, tt.wantErr, message)
			require.Equal(t, tt.wantActive, h.choice.active)
			require.Equal(t, tt.wantChanges, h.changes)
		})
	}
}

func TestConnectionsService_ConnectChatGPT_ShouldNotReplaceTheActiveProvider(t *testing.T) {
	h := newServiceHarness(&fakeChatGPT{signedIn: accountsForGolden()[0]}, fakeOllama{}, true)
	h.choice.active = "ollama"

	got, err := h.service.ConnectChatGPT(t.Context())

	require.NoError(t, err)
	require.NotNil(t, got.Connection)
	require.False(t, got.Connection.Active)
	require.Equal(t, "ollama", h.choice.active)
	require.Equal(t, 1, h.changes)
}

func TestConnectionsService_ConnectChatGPT_ShouldKeepTheAccountWhenItCannotBeChosen(t *testing.T) {
	h := newServiceHarness(&fakeChatGPT{signedIn: accountsForGolden()[0]}, fakeOllama{}, true)
	h.choice.saveErr = errors.New("database is locked")

	got, err := h.service.ConnectChatGPT(t.Context())

	require.NoError(t, err)
	require.NotNil(t, got.Connection)
	require.False(t, got.Connection.Active)
	require.Contains(t, h.logs.String(), "database is locked")
}

func TestConnectionsService_SignOutChatGPT_ShouldLeaveTheNextProviderToTheUser(t *testing.T) {
	tests := []struct {
		name       string
		active     string
		signOutErr error
		want       string
	}{
		{
			name:   "should clear the choice after a sign-out",
			active: "chatgpt",
		},
		{
			name:       "should clear the choice when the revocation was not confirmed",
			active:     "chatgpt",
			signOutErr: openai.ErrNotRevoked,
		},
		{
			name:       "should keep the choice when the sign-out failed",
			active:     "chatgpt",
			signOutErr: errors.New("the keychain is locked"),
			want:       "chatgpt",
		},
		{
			name:   "should keep another provider active",
			active: "ollama",
			want:   "ollama",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newServiceHarness(&fakeChatGPT{signOutErr: tt.signOutErr}, fakeOllama{}, true)
			h.choice.active = tt.active

			_, _ = h.service.SignOutChatGPT(t.Context(), "CONN001")

			require.Equal(t, tt.want, h.choice.active)
		})
	}
}

func TestConnectionsService_ShouldFinishTheChoiceAfterTheWindowStopsWaiting(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h := newServiceHarness(&fakeChatGPT{signedIn: accountsForGolden()[0]}, fakeOllama{}, true)

	got, err := h.service.ConnectChatGPT(ctx)
	require.NoError(t, err)
	require.NotNil(t, got.Connection)
	require.True(t, got.Connection.Active)
	require.Equal(t, "chatgpt", h.choice.active)

	_, err = h.service.SignOutChatGPT(ctx, "CONN001")
	require.NoError(t, err)
	require.Empty(t, h.choice.active)
}

func TestConnectionsService_SignOutChatGPT_ShouldSayThatTheChoiceWasNotCleared(t *testing.T) {
	h := newServiceHarness(&fakeChatGPT{}, fakeOllama{}, true)
	h.choice.active = "chatgpt"
	h.choice.saveErr = errors.New("database is locked")

	_, err := h.service.SignOutChatGPT(t.Context(), "CONN001")

	require.EqualError(t, err, "You are signed out, but ChatGPT is still selected. Choose what translates your text again.")
	require.Contains(t, h.logs.String(), "database is locked")
	require.Equal(t, 1, h.changes)
}
