package openai

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	agentName = "Personal Translator"
	hostID001 = "urn:uuid:00000000-0000-4000-8000-000000000001"
)

var (
	//go:embed testdata/account_metadata.json
	accountMetadataGolden []byte
)

type (
	fixedHostID struct{}

	harness struct {
		t          *testing.T
		auth       *Auth
		accounts   *Accounts
		session    *Session
		fake       *fakeAuth
		records    *memoryRecords
		secrets    *memorySecrets
		httpClient *http.Client
		timeout    time.Duration
		now        time.Time
		open       func(entrance string) error
		authorize  url.Values
	}
)

func (fixedHostID) EnsureHostID(context.Context) (string, error) {
	return hostID001, nil
}

func newHarness(t *testing.T, sc scenario) *harness {
	t.Helper()

	h := &harness{
		t:       t,
		fake:    newFakeAuth(t),
		records: &memoryRecords{},
		secrets: &memorySecrets{},
		now:     fixedNow,
	}
	h.fake.set(sc)
	h.accounts = NewAccounts(h.records, h.secrets)
	h.session = h.newSession()
	h.open = h.followRedirect
	h.auth = h.newAuth()
	return h
}

func (h *harness) newSession() *Session {
	s := NewSession(SessionOptions{
		Accounts:   h.accounts,
		Issuer:     h.fake.server.URL,
		HTTPClient: h.httpClient,
		Now:        h.clock,
	})
	s.server.backoff = time.Millisecond
	return s
}

func (h *harness) newAuth() *Auth {
	return New(Options{
		Session: h.session,
		HostIDs: fixedHostID{},
		OpenBrowser: func(entrance string) error {
			return h.open(entrance)
		},
		AgentName:     agentName,
		SignInTimeout: h.timeout,
	})
}

func (h *harness) clock() time.Time {
	return h.now
}

func (h *harness) signIn() (Account, error) {
	return h.auth.SignIn(h.t.Context())
}

func (h *harness) enter(entrance string) {
	h.t.Helper()

	req, err := http.NewRequestWithContext(h.t.Context(), http.MethodGet, entrance, nil)
	require.NoError(h.t, err)
	resp, err := http.DefaultTransport.RoundTrip(req)
	require.NoError(h.t, err)
	require.NoError(h.t, resp.Body.Close())
	require.Equal(h.t, http.StatusFound, resp.StatusCode)
	target, err := resp.Location()
	require.NoError(h.t, err)
	h.authorize = target.Query()
}

func (h *harness) followRedirect(entrance string) error {
	h.enter(entrance)
	query := h.authorize
	h.fake.remember(query.Get("nonce"), query.Get("code_challenge"))

	sc := h.fake.current()
	callback := url.Values{}
	callback.Set("state", query.Get("state"))
	callback.Set("code", codeValue)
	if sc.callbackError != "" {
		callback.Del("code")
		callback.Set("error", sc.callbackError)
	}
	if sc.callbackClientID != "" {
		callback.Set("client_id", sc.callbackClientID)
	}

	return h.get(query.Get("redirect_uri") + "?" + callback.Encode())
}

func (h *harness) get(target string) error {
	req, err := http.NewRequestWithContext(h.t.Context(), http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func pick(values url.Values, keys url.Values) url.Values {
	picked := url.Values{}
	for key := range keys {
		if value, ok := values[key]; ok {
			picked[key] = value
		}
	}
	return picked
}

func (h *harness) credentialsOf(account Account) credentials {
	h.t.Helper()

	raw, err := h.secrets.Fetch(account.ConnectionID)
	require.NoError(h.t, err)
	var creds credentials
	require.NoError(h.t, json.Unmarshal(raw, &creds))
	return creds
}

func (h *harness) requireNothingSaved() {
	h.t.Helper()

	require.Empty(h.t, h.records.all())
	require.Empty(h.t, h.secrets.all())
}

func compactJSON(t *testing.T, indented []byte) json.RawMessage {
	t.Helper()

	var compact bytes.Buffer
	require.NoError(t, json.Compact(&compact, indented))
	return compact.Bytes()
}

func TestAuth_SignIn_ShouldRegisterANewClientAndStoreTheAccount(t *testing.T) {
	h := newHarness(t, newRegistration())

	account, err := h.signIn()

	require.NoError(t, err)

	wantAuthorize := url.Values{
		"client_id":             {"dynamic_agent_client"},
		"agent_name_hint":       {agentName},
		"ext_agent_host_id":     {hostID001},
		"response_type":         {"code"},
		"scope":                 {fullScope},
		"resource":              {"https://api.openai.com/v1"},
		"code_challenge_method": {"S256"},
	}
	require.Equal(t, wantAuthorize, pick(h.authorize, wantAuthorize))
	require.NotEmpty(t, h.authorize.Get("state"))
	require.NotEmpty(t, h.authorize.Get("nonce"))
	require.NotEqual(t, h.authorize.Get("state"), h.authorize.Get("nonce"))
	require.Empty(t, h.authorize.Get("id_token_hint"))
	require.Empty(t, h.authorize.Get("login_hint"))
	require.Empty(t, h.authorize.Get("prompt"))

	redirect, err := url.Parse(h.authorize.Get("redirect_uri"))
	require.NoError(t, err)
	require.Equal(t, "http", redirect.Scheme)
	require.Equal(t, "127.0.0.1", redirect.Hostname())
	require.NotEmpty(t, redirect.Port())
	require.Equal(t, "/auth/callback", redirect.Path)

	requests := h.fake.requests()
	require.Len(t, requests, 1)
	wantExchange := url.Values{
		"grant_type":   {"authorization_code"},
		"client_id":    {clientID001},
		"code":         {codeValue},
		"redirect_uri": {redirect.String()},
		"resource":     {"https://api.openai.com/v1"},
	}
	require.Equal(t, wantExchange, pick(requests[0], wantExchange))
	require.NotEmpty(t, requests[0].Get("code_verifier"))

	require.Equal(t, Account{
		ConnectionID:     account.ConnectionID,
		Label:            email001,
		Email:            email001,
		PlanUsageEnabled: true,
		WelcomePending:   true,
	}, account)

	require.Equal(t, credentials{
		ClientID:  clientID001,
		Subject:   subject001,
		Identity:  h.fake.lastIDToken(),
		Access:    "access_001",
		Refresh:   "refresh_001",
		Type:      "Bearer",
		Scopes:    []string{"openid", "profile", "email", "offline_access", "resource.invoke", "chatgpt.tokens.use.direct"},
		ExpiresAt: fixedNow.Add(time.Hour),
		SavedAt:   fixedNow,
	}, h.credentialsOf(account))

	require.Equal(t, []Record{
		{
			ID:         account.ConnectionID,
			ExternalID: clientID001 + "|" + subject001,
			Label:      email001,
			Metadata:   compactJSON(t, accountMetadataGolden),
		},
	}, h.records.all())
}

func TestAuth_SignIn_ShouldReuseTheRegisteredClientOnTheNextSignIn(t *testing.T) {
	h := newHarness(t, newRegistration())
	first, err := h.signIn()
	require.NoError(t, err)
	firstIDToken := h.fake.lastIDToken()

	h.fake.set(scenario{})
	second, err := h.signIn()

	require.NoError(t, err)
	wantAuthorize := url.Values{
		"client_id":         {clientID001},
		"ext_agent_host_id": {hostID001},
		"id_token_hint":     {firstIDToken},
		"login_hint":        {email001},
	}
	require.Equal(t, wantAuthorize, pick(h.authorize, wantAuthorize))
	require.Empty(t, h.authorize.Get("agent_name_hint"))
	require.Empty(t, h.authorize.Get("prompt"))

	requests := h.fake.requests()
	require.Equal(t, clientID001, requests[1].Get("client_id"))

	require.Len(t, h.records.all(), 1)
	require.Equal(t, first.ConnectionID, second.ConnectionID)
	require.Equal(t, "access_002", h.credentialsOf(second).Access)
	require.Equal(t, "refresh_002", h.credentialsOf(second).Refresh)
}

func TestAuth_SignIn_ShouldKeepTheSignInWhenPlanUsageIsNotGranted(t *testing.T) {
	sc := newRegistration()
	sc.scope = "openid profile email offline_access resource.invoke"
	h := newHarness(t, sc)

	account, err := h.signIn()

	require.NoError(t, err)
	require.Equal(t, Account{
		ConnectionID:     account.ConnectionID,
		Label:            email001,
		Email:            email001,
		PlanUsageEnabled: false,
		WelcomePending:   false,
	}, account)
	require.Equal(t, []string{"openid", "profile", "email", "offline_access", "resource.invoke"}, h.credentialsOf(account).Scopes)
}

func TestAuth_EnablePlanUsage_ShouldAskForConsentWithEveryScope(t *testing.T) {
	sc := newRegistration()
	sc.scope = planOffScope
	h, first := newSignedIn(t, sc)
	idToken := h.fake.lastIDToken()

	account, err := h.auth.EnablePlanUsage(t.Context())

	require.NoError(t, err)
	wantAuthorize := url.Values{
		"client_id":     {clientID001},
		"id_token_hint": {idToken},
		"scope":         {fullScope},
		"prompt":        {"consent"},
	}
	require.Equal(t, wantAuthorize, pick(h.authorize, wantAuthorize))
	first.PlanUsageEnabled = true
	first.WelcomePending = true
	require.Equal(t, first, account)
	h.requireListed(first)
}

func TestAuth_SignIn_ShouldStopWhenTheUserNeverReturns(t *testing.T) {
	h := newHarness(t, newRegistration())
	h.timeout = 250 * time.Millisecond
	h.auth = h.newAuth()
	h.open = func(entrance string) error {
		h.enter(entrance)
		return nil
	}

	_, err := h.signIn()

	require.ErrorIs(t, err, ErrSignInTimedOut)
	h.requireNothingSaved()
	h.requireLoopbackClosed()
}

func TestAuth_CancelSignIn_ShouldStopTheRunningSignIn(t *testing.T) {
	h := newHarness(t, newRegistration())
	h.open = func(entrance string) error {
		h.enter(entrance)
		h.auth.CancelSignIn()
		return nil
	}

	_, err := h.signIn()

	require.ErrorIs(t, err, ErrSignInCancelled)
	h.requireNothingSaved()
	h.requireLoopbackClosed()
}

func TestAuth_CancelSignIn_ShouldAllowAnotherSignIn(t *testing.T) {
	h := newHarness(t, newRegistration())
	h.open = func(string) error {
		h.auth.CancelSignIn()
		return nil
	}
	_, err := h.signIn()
	require.ErrorIs(t, err, ErrSignInCancelled)

	h.auth.CancelSignIn()
	h.open = h.followRedirect
	account, err := h.signIn()

	require.NoError(t, err)
	require.Equal(t, email001, account.Email)
}

func TestAuth_CancelSignIn_ShouldReturnAnAccountAlreadyBeingSaved(t *testing.T) {
	h := newHarness(t, newRegistration())
	h.secrets.beforeSave = h.auth.CancelSignIn

	account, err := h.signIn()

	require.NoError(t, err)
	accounts, err := h.accounts.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Account{account}, accounts)
}

func TestAuth_SignIn_ShouldStopWithItsContext(t *testing.T) {
	h := newHarness(t, newRegistration())
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	h.open = func(string) error {
		cancel()
		return nil
	}

	_, err := h.auth.SignIn(ctx)

	require.ErrorIs(t, err, context.Canceled)
	h.requireNothingSaved()
}

func TestAuth_Close_ShouldWaitForTheRunningSignIn(t *testing.T) {
	h := newHarness(t, newRegistration())
	opened := make(chan struct{})
	h.open = func(string) error {
		close(opened)
		return nil
	}
	finished := make(chan error, 1)
	go func() {
		_, err := h.signIn()
		finished <- err
	}()
	<-opened

	h.auth.Close()

	h.auth.mu.Lock()
	running := h.auth.running
	h.auth.mu.Unlock()
	require.Nil(t, running)
	require.ErrorIs(t, <-finished, ErrClosed)
	_, err := h.signIn()
	require.ErrorIs(t, err, ErrClosed)
	h.requireNothingSaved()
}

func TestAuth_SignIn_ShouldNotCallASlowServerAUserTimeout(t *testing.T) {
	h := newHarness(t, newRegistration())
	h.httpClient = &http.Client{Timeout: time.Nanosecond}
	h.restart()

	_, err := h.signIn()

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, ErrSignInTimedOut)
}

func TestAuth_SignIn_ShouldHideTheIDTokenFromTheBrowserCommand(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	idToken := h.fake.lastIDToken()
	var opened string
	h.open = func(entrance string) error {
		opened = entrance
		return h.followRedirect(entrance)
	}

	h.fake.set(scenario{})
	_, err = h.signIn()

	require.NoError(t, err)
	require.Equal(t, idToken, h.authorize.Get("id_token_hint"))
	require.NotContains(t, opened, idToken)
}

func TestAuth_SignIn_ShouldConnectWithoutPlanUsageWhenThereIsNoRefreshToken(t *testing.T) {
	sc := newRegistration()
	sc.noRefreshToken = true
	h := newHarness(t, sc)

	account, err := h.signIn()

	require.NoError(t, err)
	require.Equal(t, Account{
		ConnectionID: account.ConnectionID,
		Label:        email001,
		Email:        email001,
	}, account)
	require.Equal(t, "access_001", h.credentialsOf(account).Access)
}

func TestAuth_SignIn_ShouldRunOneSignInAtATime(t *testing.T) {
	h := newHarness(t, newRegistration())
	var nested error
	h.open = func(entrance string) error {
		_, nested = h.signIn()
		return h.followRedirect(entrance)
	}

	_, err := h.signIn()

	require.NoError(t, err)
	require.ErrorIs(t, nested, ErrSignInInProgress)
}

func TestAuth_SignIn_ShouldCloseTheLoopbackWhenDone(t *testing.T) {
	h := newHarness(t, newRegistration())

	_, err := h.signIn()

	require.NoError(t, err)
	h.requireLoopbackClosed()
}

func TestAuth_SignIn_ShouldFailWhenTheBrowserCannotOpen(t *testing.T) {
	h := newHarness(t, newRegistration())
	noBrowser := errors.New("no default browser")
	h.open = func(string) error {
		return noBrowser
	}

	_, err := h.signIn()

	require.ErrorIs(t, err, noBrowser)
	h.requireNothingSaved()
}

func (h *harness) requireLoopbackClosed() {
	h.t.Helper()

	redirect, err := url.Parse(h.authorize.Get("redirect_uri"))
	require.NoError(h.t, err)

	var dialer net.Dialer
	conn, err := dialer.DialContext(h.t.Context(), "tcp", redirect.Host)
	if err == nil {
		require.NoError(h.t, conn.Close())
	}
	require.Error(h.t, err, "the loopback listener should be closed after the sign-in")
}

func TestNew_ShouldGiveTheUserTenMinutesByDefault(t *testing.T) {
	require.Equal(t, 10*time.Minute, New(Options{Session: NewSession(SessionOptions{})}).timeout)
}
