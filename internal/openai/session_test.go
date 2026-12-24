package openai

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	planOffScope = "openid profile email offline_access resource.invoke"
)

func newSignedIn(t *testing.T, sc scenario) (*harness, Account) {
	t.Helper()

	h := newHarness(t, sc)
	account, err := h.signIn()
	require.NoError(t, err)
	h.fake.set(scenario{})
	return h, account
}

func (h *harness) accessToken() (string, error) {
	access, err := h.session.ensureAccess(h.t.Context())
	if err != nil {
		return "", err
	}
	return access.token, nil
}

func (h *harness) restart() {
	h.session = h.newSession()
	h.auth = h.newAuth()
}

func (h *harness) requireListed(want Account) {
	h.t.Helper()

	accounts, err := h.accounts.List(h.t.Context())
	require.NoError(h.t, err)
	require.Equal(h.t, []Account{want}, accounts)
}

func needingSignIn(account Account) Account {
	account.NeedsSignIn = true
	account.WelcomePending = false
	return account
}

func TestSession_Access_ShouldReplaceEveryTokenWhenItExpires(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	idToken := h.fake.lastIDToken()
	h.now = fixedNow.Add(2 * time.Hour)
	earliest := h.now.Add(30 * time.Minute)
	h.fake.set(scenario{
		refreshScope:    "openid chatgpt.tokens.use.direct",
		earliestRefresh: earliest.Unix(),
	})

	token, err := h.accessToken()

	require.NoError(t, err)
	require.Equal(t, "access_002", token)
	requests := h.fake.requests()
	require.Len(t, requests, 2)
	require.Equal(t, url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID001},
		"refresh_token": {"refresh_001"},
		"resource":      {"https://api.openai.com/v1"},
	}, requests[1])
	require.Equal(t, credentials{
		ClientID:          clientID001,
		Subject:           subject001,
		Identity:          idToken,
		Access:            "access_002",
		Refresh:           "refresh_002",
		Type:              "Bearer",
		Scopes:            []string{"openid", "chatgpt.tokens.use.direct"},
		ExpiresAt:         h.now.Add(time.Hour),
		EarliestRefreshAt: earliest,
		SavedAt:           h.now,
	}, h.credentialsOf(account))
	h.requireListed(account)
}

func TestSession_Access_ShouldUseTheReplacedRefreshTokenNextTime(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	_, err := h.accessToken()
	require.NoError(t, err)

	h.restart()
	h.now = fixedNow.Add(3 * time.Hour)
	token, err := h.accessToken()

	require.NoError(t, err)
	require.Equal(t, "access_003", token)
}

func TestSession_Access_ShouldRefreshOnlyWhenItIsDue(t *testing.T) {
	tests := []struct {
		name     string
		earliest any
		after    time.Duration
		want     string
	}{
		{
			name:  "should keep a token with more than five minutes left",
			after: 55*time.Minute - time.Second,
			want:  "access_001",
		},
		{
			name:  "should refresh with five minutes left",
			after: 55 * time.Minute,
			want:  "access_002",
		},
		{
			name:     "should wait for the earliest refresh",
			earliest: fixedNow.Add(58 * time.Minute).Unix(),
			after:    57 * time.Minute,
			want:     "access_001",
		},
		{
			name:     "should refresh from the earliest refresh on",
			earliest: fixedNow.Add(58 * time.Minute).Format(time.RFC3339),
			after:    58 * time.Minute,
			want:     "access_002",
		},
		{
			name:     "should refresh an expired token whatever the earliest refresh says",
			earliest: fixedNow.Add(2 * time.Hour).Unix(),
			after:    time.Hour,
			want:     "access_002",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := newRegistration()
			sc.earliestRefresh = tt.earliest
			h, _ := newSignedIn(t, sc)
			h.now = fixedNow.Add(tt.after)

			token, err := h.accessToken()

			require.NoError(t, err)
			require.Equal(t, tt.want, token)
		})
	}
}

func TestSession_Access_ShouldRefreshOnceForConcurrentCallers(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	tokens := make([]string, 8)
	errs := make([]error, len(tokens))

	var wg sync.WaitGroup
	for i := range tokens {
		wg.Go(func() {
			tokens[i], errs[i] = h.accessToken()
		})
	}
	wg.Wait()

	for i := range tokens {
		require.NoError(t, errs[i])
		require.Equal(t, "access_002", tokens[i])
	}
	require.Len(t, h.fake.requests(), 2)
}

func TestSession_RenewAccess_ShouldRefreshOnceForCallersWithTheSameToken(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	rejected, err := h.session.ensureAccess(t.Context())
	require.NoError(t, err)

	for range 2 {
		renewed, err := h.session.renewAccess(t.Context(), rejected)
		require.NoError(t, err)
		require.Equal(t, "access_002", renewed.token)
	}

	require.Len(t, h.fake.requests(), 2)
}

func TestSession_RenewAccess_ShouldUseTokensAnotherCopyRefreshed(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	rejected, err := h.session.ensureAccess(t.Context())
	require.NoError(t, err)
	h.now = fixedNow.Add(time.Minute)
	other := h.newSession()
	_, err = other.ensureAccess(t.Context())
	require.NoError(t, err)
	_, err = other.renewAccess(t.Context(), rejected)
	require.NoError(t, err)

	renewed, err := h.session.renewAccess(t.Context(), rejected)

	require.NoError(t, err)
	require.Equal(t, "access_002", renewed.token)
	require.Len(t, h.fake.requests(), 2)
}

func TestSession_RejectAccess_ShouldLeaveANewerSignInAlone(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	rejected, err := h.session.ensureAccess(t.Context())
	require.NoError(t, err)
	_, err = h.signIn()
	require.NoError(t, err)

	require.NoError(t, h.session.rejectAccess(t.Context(), rejected))

	h.requireListed(account)
}

func TestSession_Access_ShouldAskForASignInAfterATerminalRefreshError(t *testing.T) {
	for _, code := range []string{
		"invalid_grant",
		"invalid_refresh_token",
		"token_expired",
		"refresh_token_expired",
		"refresh_token_invalidated",
		"refresh_token_reused",
	} {
		t.Run("should ask after "+code, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			idToken := h.fake.lastIDToken()
			h.now = fixedNow.Add(55 * time.Minute)
			h.fake.set(scenario{
				refreshStatus: http.StatusBadRequest,
				refreshError:  code,
			})

			_, err := h.accessToken()

			require.ErrorIs(t, err, ErrSignInRequired)
			require.NotContains(t, err.Error(), leakedToken)
			require.Equal(t, credentials{
				ClientID: clientID001,
				Subject:  subject001,
				Identity: idToken,
				SavedAt:  fixedNow,
			}, h.credentialsOf(account))
			h.requireListed(needingSignIn(account))

			h.fake.set(scenario{})
			again, err := h.signIn()
			require.NoError(t, err)
			require.Equal(t, account, again)
			require.Equal(t, idToken, h.authorize.Get("id_token_hint"))
			token, err := h.accessToken()
			require.NoError(t, err)
			require.Equal(t, "access_002", token)
		})
	}
}

func TestSession_Access_ShouldKeepTheTokensAfterATemporaryFailure(t *testing.T) {
	tests := []struct {
		name     string
		scenario scenario
		wantErr  error
	}{
		{
			name: "should keep them when the server fails",
			scenario: scenario{
				refreshStatus: http.StatusServiceUnavailable,
			},
			wantErr: ErrUnavailable,
		},
		{
			name: "should keep them when discovery fails",
			scenario: scenario{
				discoveryStatus: http.StatusBadGateway,
			},
			wantErr: ErrUnavailable,
		},
		{
			name: "should keep them when the client is not valid",
			scenario: scenario{
				refreshStatus: http.StatusUnauthorized,
				refreshError:  "invalid_client",
			},
			wantErr: ErrClientRejected,
		},
		{
			name: "should keep them after a 401 with no code",
			scenario: scenario{
				refreshStatus: http.StatusUnauthorized,
			},
			wantErr: ErrRequestRejected,
		},
		{
			name: "should keep them when the answer cannot be read",
			scenario: scenario{
				refreshBody: "SECRET-VALUE",
			},
			wantErr: ErrInvalidTokenResponse,
		},
		{
			name: "should keep them when the answer has no lifetime",
			scenario: scenario{
				refreshBody: `{"access_token":"SECRET-VALUE"}`,
			},
			wantErr: ErrInvalidTokenResponse,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			before := h.credentialsOf(account)
			h.fake.set(tt.scenario)

			h.now = fixedNow.Add(56 * time.Minute)
			stillValid, validErr := h.accessToken()
			h.now = fixedNow.Add(time.Hour)
			_, expiredErr := h.accessToken()

			require.NoError(t, validErr)
			require.Equal(t, "access_001", stillValid)
			require.ErrorIs(t, expiredErr, tt.wantErr)
			require.NotErrorIs(t, expiredErr, ErrSignInRequired)
			require.NotContains(t, expiredErr.Error(), leakedToken)
			require.Equal(t, before, h.credentialsOf(account))
			h.requireListed(account)
		})
	}
}

func TestSession_Access_ShouldFinishARefreshItsCallerGaveUpOn(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	reached, gate := make(chan struct{}), make(chan struct{})
	h.fake.set(scenario{
		refreshReached: reached,
		refreshGate:    gate,
	})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	finished := make(chan error, 1)
	go func() {
		_, err := h.session.ensureAccess(ctx)
		finished <- err
	}()

	<-reached
	cancel()
	closed := make(chan struct{})
	go func() {
		h.session.Close()
		close(closed)
	}()
	<-h.session.closing.Done()
	select {
	case <-closed:
		require.Fail(t, "the session closed before the refresh was saved")
	default:
	}
	close(gate)

	require.NoError(t, <-finished)
	<-closed
	require.Equal(t, "refresh_002", h.credentialsOf(account).Refresh)
	_, err := h.accessToken()
	require.ErrorIs(t, err, ErrClosed)
}

func TestSession_Access_ShouldKeepARefreshTheKeychainRefused(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	h.secrets.saveErr = errSecrets

	token, err := h.accessToken()
	require.NoError(t, err)
	require.Equal(t, "access_002", token)
	require.Equal(t, "refresh_001", h.credentialsOf(account).Refresh)
	h.secrets.saveErr = nil
	token, err = h.accessToken()

	require.NoError(t, err)
	require.Equal(t, "access_002", token)
	require.Equal(t, "refresh_002", h.credentialsOf(account).Refresh)
	require.Len(t, h.fake.requests(), 2)
}

func TestSession_Access_ShouldUseTokensAnotherCopyRefreshed(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	_, err := h.newSession().ensureAccess(t.Context())
	require.NoError(t, err)

	token, err := h.accessToken()

	require.NoError(t, err)
	require.Equal(t, "access_002", token)
	require.Len(t, h.fake.requests(), 2)
}

func TestSession_Access_ShouldReadTheKeychainOnceWhileTheTokenLasts(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	h.restart()
	h.secrets.fetches = 0

	for range 3 {
		token, err := h.accessToken()
		require.NoError(t, err)
		require.Equal(t, "access_001", token)
	}

	require.Equal(t, 1, h.secrets.fetches)
}

func TestSession_Access_ShouldStopUsingAPlanThatIsNoLongerShared(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	h.fake.set(scenario{refreshScope: planOffScope})

	_, err := h.accessToken()

	require.ErrorIs(t, err, ErrPlanUsageOff)
	accounts, err := h.accounts.List(t.Context())
	require.NoError(t, err)
	account.PlanUsageEnabled = false
	account.WelcomePending = false
	require.Equal(t, []Account{account}, accounts)
}

func TestSession_Access_ShouldRefuseAnUnusableAccount(t *testing.T) {
	noPlanUsage := newRegistration()
	noPlanUsage.scope = planOffScope

	tests := []struct {
		name            string
		scenario        scenario
		spoil           func(h *harness, id string)
		wantErr         error
		wantNeedsSignIn bool
	}{
		{
			name:     "should ask for a sign-in when the tokens are gone",
			scenario: newRegistration(),
			spoil: func(h *harness, id string) {
				require.NoError(h.t, h.secrets.Delete(id))
			},
			wantErr:         ErrSignInRequired,
			wantNeedsSignIn: true,
		},
		{
			name:     "should ask for a sign-in when the tokens cannot be decoded",
			scenario: newRegistration(),
			spoil: func(h *harness, id string) {
				require.NoError(h.t, h.secrets.Save(id, []byte("not json")))
			},
			wantErr:         ErrSignInRequired,
			wantNeedsSignIn: true,
		},
		{
			name:     "should ask for a sign-in when there is no access token",
			scenario: newRegistration(),
			spoil: func(h *harness, id string) {
				require.NoError(h.t, h.secrets.Save(id, []byte("{}")))
			},
			wantErr:         ErrSignInRequired,
			wantNeedsSignIn: true,
		},
		{
			name:     "should ask for a sign-in when the record says so",
			scenario: newRegistration(),
			spoil: func(h *harness, _ string) {
				h.records.records[0].NeedsSignIn = true
			},
			wantErr:         ErrSignInRequired,
			wantNeedsSignIn: true,
		},
		{
			name:     "should report a locked keychain as it is",
			scenario: newRegistration(),
			spoil: func(h *harness, _ string) {
				h.secrets.fetchErr = errSecrets
			},
			wantErr: errSecrets,
		},
		{
			name:     "should not use a plan the user did not share",
			scenario: noPlanUsage,
			spoil:    func(*harness, string) {},
			wantErr:  ErrPlanUsageOff,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, tt.scenario)
			h.restart()
			tt.spoil(h, account.ConnectionID)

			token, err := h.accessToken()

			require.ErrorIs(t, err, tt.wantErr)
			require.Empty(t, token)
			if tt.wantNeedsSignIn {
				account = needingSignIn(account)
			}
			h.requireListed(account)
		})
	}
}

func TestSession_SignOut_ShouldRevokeAndForgetTheTokens(t *testing.T) {
	tests := []struct {
		name     string
		statuses []int
		attempts int
	}{
		{
			name:     "should revoke at the first attempt",
			attempts: 1,
		},
		{
			name:     "should retry while the server fails",
			statuses: []int{http.StatusBadGateway, http.StatusServiceUnavailable},
			attempts: 3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			h.restart()
			h.fake.set(scenario{revokeStatuses: tt.statuses})

			err := h.session.SignOut(t.Context(), account.ConnectionID)

			require.NoError(t, err)
			revocations := h.fake.revocations()
			require.Len(t, revocations, tt.attempts)
			for _, form := range revocations {
				require.Equal(t, url.Values{
					"token":           {"refresh_001"},
					"token_type_hint": {"refresh_token"},
					"client_id":       {clientID001},
				}, form)
			}
			h.requireSignedOut()
		})
	}
}

func (h *harness) requireSignedOut() {
	h.t.Helper()

	require.Empty(h.t, h.secrets.all())
	accounts, err := h.accounts.List(h.t.Context())
	require.NoError(h.t, err)
	require.Empty(h.t, accounts)
	_, err = h.accessToken()
	require.ErrorIs(h.t, err, ErrSignInRequired)
}

func TestSession_SignOut_ShouldSayWhenTheRevocationWasNotConfirmed(t *testing.T) {
	tests := []struct {
		name     string
		scenario scenario
		attempts int
	}{
		{
			name: "should give up after three failures",
			scenario: scenario{
				revokeStatuses: []int{http.StatusBadGateway, http.StatusBadGateway, http.StatusBadGateway},
			},
			attempts: 3,
		},
		{
			name: "should not repeat a request the server refused",
			scenario: scenario{
				revokeStatuses: []int{http.StatusBadRequest},
			},
			attempts: 1,
		},
		{
			name: "should say so when the server has no revocation endpoint",
			scenario: scenario{
				noRevocation: true,
			},
			attempts: 0,
		},
		{
			name: "should say so when discovery fails",
			scenario: scenario{
				discoveryStatus: http.StatusBadGateway,
			},
			attempts: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			h.fake.set(tt.scenario)

			err := h.session.SignOut(t.Context(), account.ConnectionID)

			require.ErrorIs(t, err, ErrNotRevoked)
			require.Len(t, h.fake.revocations(), tt.attempts)
			h.requireSignedOut()
		})
	}
}

func TestSession_SignOut_ShouldStillForgetTheTokensOnQuit(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.session.server.backoff = time.Hour
	h.fake.set(scenario{revokeStatuses: []int{http.StatusBadGateway}})
	finished := make(chan error, 1)
	go func() {
		finished <- h.session.SignOut(t.Context(), account.ConnectionID)
	}()
	require.Eventually(t, func() bool {
		return len(h.fake.revocations()) == 1
	}, 5*time.Second, time.Millisecond)

	h.session.Close()

	err := <-finished
	require.ErrorIs(t, err, ErrNotRevoked)
	require.ErrorIs(t, err, ErrClosed)
	require.Empty(t, h.secrets.all())
}

func TestSession_SignOut_ShouldKeepTheAccountWhenTheKeychainRefuses(t *testing.T) {
	tests := []struct {
		name string
		fail func(h *harness)
	}{
		{
			name: "should keep it when the tokens cannot be read",
			fail: func(h *harness) {
				h.secrets.fetchErr = errSecrets
			},
		},
		{
			name: "should keep it when the tokens cannot be deleted",
			fail: func(h *harness) {
				h.secrets.deleteErr = errSecrets
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			h.restart()
			tt.fail(h)

			err := h.session.SignOut(t.Context(), account.ConnectionID)

			require.ErrorIs(t, err, errSecrets)
			require.NotErrorIs(t, err, ErrNotRevoked)
			h.requireListed(account)
		})
	}
}

func TestSession_SignOut_ShouldRejectAnUnknownConnection(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())

	err := h.session.SignOut(t.Context(), "missing")

	require.ErrorIs(t, err, ErrNotFound)
	require.Empty(t, h.fake.revocations())
	h.requireListed(account)
}

func TestAuth_SignIn_ShouldReuseTheClientAfterASignOut(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	require.NoError(t, h.session.AcknowledgeWelcome(t.Context(), account.ConnectionID))
	require.NoError(t, h.session.SignOut(t.Context(), account.ConnectionID))

	again, err := h.signIn()

	require.NoError(t, err)
	wantAuthorize := url.Values{
		"client_id":         {clientID001},
		"ext_agent_host_id": {hostID001},
	}
	require.Equal(t, wantAuthorize, pick(h.authorize, wantAuthorize))
	require.Empty(t, h.authorize.Get("agent_name_hint"))
	require.Empty(t, h.authorize.Get("id_token_hint"))
	account.WelcomePending = false
	require.Equal(t, account, again)
	accounts, err := h.accounts.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Account{account}, accounts)
	token, err := h.accessToken()
	require.NoError(t, err)
	require.Equal(t, "access_002", token)
}

func TestSession_AcknowledgeWelcome_ShouldShowTheWelcomeOnlyOnce(t *testing.T) {
	h := newHarness(t, newRegistration())
	signedIn, err := h.signIn()
	require.NoError(t, err)
	require.True(t, signedIn.WelcomePending)

	require.NoError(t, h.session.AcknowledgeWelcome(t.Context(), signedIn.ConnectionID))
	afterAck, err := h.accounts.List(t.Context())
	require.NoError(t, err)
	h.fake.set(scenario{})
	again, err := h.signIn()
	require.NoError(t, err)

	signedIn.WelcomePending = false
	require.Equal(t, []Account{signedIn}, afterAck)
	require.Equal(t, signedIn, again)
}

func TestSession_AcknowledgeWelcome_ShouldRejectAnUnknownConnection(t *testing.T) {
	h := newHarness(t, newRegistration())

	err := h.session.AcknowledgeWelcome(t.Context(), "missing")

	require.ErrorIs(t, err, ErrNotFound)
}

func TestSession_AcknowledgeWelcome_ShouldSurviveARefreshThatFails(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	reached, gate := make(chan struct{}), make(chan struct{})
	h.fake.set(scenario{
		refreshReached: reached,
		refreshGate:    gate,
		refreshStatus:  http.StatusBadRequest,
		refreshError:   "invalid_grant",
	})
	refreshed := make(chan error, 1)
	go func() {
		_, err := h.accessToken()
		refreshed <- err
	}()
	<-reached
	acknowledged := make(chan error, 1)
	go func() {
		acknowledged <- h.session.AcknowledgeWelcome(t.Context(), account.ConnectionID)
	}()
	select {
	case err := <-acknowledged:
		require.Fail(t, "the welcome was saved in the middle of a refresh", "error: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)

	require.ErrorIs(t, <-refreshed, ErrSignInRequired)
	require.NoError(t, <-acknowledged)

	h.requireListed(needingSignIn(account))
	h.fake.set(scenario{})
	again, err := h.signIn()
	require.NoError(t, err)
	account.WelcomePending = false
	require.Equal(t, account, again)
}

func TestSession_Close_ShouldSaveARefreshTheKeychainRefusedBefore(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	h.secrets.saveErr = errSecrets
	_, err := h.accessToken()
	require.NoError(t, err)
	h.secrets.saveErr = nil

	h.session.Close()

	require.Equal(t, "refresh_002", h.credentialsOf(account).Refresh)
}

func TestSession_Access_ShouldNotWriteBackTokensDeletedOutsideTheApp(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	require.NoError(t, h.secrets.Delete(account.ConnectionID))
	h.now = fixedNow.Add(time.Hour)

	_, err := h.accessToken()

	require.ErrorIs(t, err, ErrSignInRequired)
	require.Empty(t, h.secrets.all())
	require.Len(t, h.fake.requests(), 1)
	h.requireListed(needingSignIn(account))
}

func TestSession_Access_ShouldRefreshWhileTheKeychainIsLocked(t *testing.T) {
	h, _ := newSignedIn(t, newRegistration())
	h.secrets.fetchErr = errSecrets
	h.now = fixedNow.Add(time.Hour)

	token, err := h.accessToken()

	require.NoError(t, err)
	require.Equal(t, "access_002", token)
}

func TestSession_Access_ShouldReportAStateItCouldNotSave(t *testing.T) {
	expired := scenario{
		refreshStatus: http.StatusBadRequest,
		refreshError:  "invalid_grant",
	}

	tests := []struct {
		name     string
		scenario scenario
		fail     func(h *harness, id string)
		wantErrs []error
	}{
		{
			name:     "should report a spent token that stays in the keychain",
			scenario: expired,
			fail: func(h *harness, _ string) {
				h.secrets.saveErr = errSecrets
			},
			wantErrs: []error{ErrSignInRequired, errSecrets},
		},
		{
			name:     "should report a spent session still marked as connected",
			scenario: expired,
			fail: func(h *harness, _ string) {
				h.records.saveErr = errRecords
			},
			wantErrs: []error{ErrSignInRequired, errRecords},
		},
		{
			name: "should report missing tokens still marked as connected",
			fail: func(h *harness, id string) {
				require.NoError(h.t, h.secrets.Delete(id))
				h.records.saveErr = errRecords
			},
			wantErrs: []error{ErrSignInRequired, errRecords},
		},
		{
			name:     "should report a plan still marked as shared",
			scenario: scenario{refreshScope: planOffScope},
			fail: func(h *harness, _ string) {
				h.records.saveErr = errRecords
			},
			wantErrs: []error{ErrPlanUsageOff, errRecords},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, account := newSignedIn(t, newRegistration())
			h.now = fixedNow.Add(time.Hour)
			h.fake.set(tt.scenario)
			tt.fail(h, account.ConnectionID)

			_, first := h.accessToken()
			token, second := h.accessToken()

			for _, want := range tt.wantErrs {
				require.ErrorIs(t, first, want)
			}
			require.ErrorIs(t, second, tt.wantErrs[0])
			require.Empty(t, token)
		})
	}
}

func TestSession_SignOut_ShouldRunAgainAfterTheRecordFails(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.records.saveErr = errRecords

	err := h.session.SignOut(t.Context(), account.ConnectionID)

	require.ErrorIs(t, err, errRecords)
	require.NotErrorIs(t, err, ErrNotRevoked)
	require.NotEmpty(t, h.secrets.all())
	h.requireListed(account)
	h.records.saveErr = nil
	require.NoError(t, h.session.SignOut(t.Context(), account.ConnectionID))
	h.requireSignedOut()
}

func TestSession_SignOut_ShouldFinishWhenItsCallerGaveUp(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.session.server.backoff = time.Hour
	h.fake.set(scenario{revokeStatuses: []int{http.StatusBadGateway}})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	finished := make(chan error, 1)
	go func() {
		finished <- h.session.SignOut(ctx, account.ConnectionID)
	}()
	require.Eventually(t, func() bool {
		return len(h.fake.revocations()) == 1
	}, 5*time.Second, time.Millisecond)

	cancel()

	require.ErrorIs(t, <-finished, ErrNotRevoked)
	h.requireSignedOut()
}

func TestSession_SignOut_ShouldRevokeTheTokenAnotherCopyRefreshed(t *testing.T) {
	h, account := newSignedIn(t, newRegistration())
	h.now = fixedNow.Add(time.Hour)
	_, err := h.newSession().ensureAccess(t.Context())
	require.NoError(t, err)

	require.NoError(t, h.session.SignOut(t.Context(), account.ConnectionID))

	require.Equal(t, []url.Values{
		{
			"token":           {"refresh_002"},
			"token_type_hint": {"refresh_token"},
			"client_id":       {clientID001},
		},
	}, h.fake.revocations())
}
