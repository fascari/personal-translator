package openai

import (
	"cmp"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"
)

const (
	clientID001  = "oaiapp_001"
	clientID002  = "oaiapp_002"
	subject001   = "user_001"
	subject002   = "user_002"
	email001     = "ana@example.com"
	name001      = "Ana Example"
	codeValue    = "code_001"
	keyID001     = "key_001"
	keyID002     = "key_002"
	requestID001 = "req_001"
	leakedToken  = "SECRET-VALUE"
	fullScope    = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
)

var (
	testKeyOnce  = sync.OnceValue(newTestKey)
	otherKeyOnce = sync.OnceValue(newTestKey)
	fixedNow     = time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
)

type (
	scenario struct {
		callbackError    string
		callbackClientID string
		tokenError       string
		tokenBody        string
		scope            string
		subject          string
		nonce            string
		audience         string
		issuer           string
		expiresIn        int64
		expired          bool
		foreignKey       bool
		noRefreshToken   bool
		noSubject        bool
		tokenRedirect    string
		discoveryStatus  int
		keysStatus       int
		keysBody         string
		extraAudience    string
		authorizedParty  string
		earliestRefresh  any
		refreshStatus    int
		refreshError     string
		refreshBody      string
		refreshScope     string
		refreshGate      chan struct{}
		refreshReached   chan struct{}
		revokeStatuses   []int
		noRevocation     bool
	}

	fakeAuth struct {
		server *httptest.Server

		mu          sync.Mutex
		scenario    scenario
		nonce       string
		challenge   string
		issued      int
		idToken     string
		tokenForms  []url.Values
		revokeForms []url.Values
	}
)

func newTestKey() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}

func newRegistration() scenario {
	return scenario{callbackClientID: clientID001}
}

func newFakeAuth(t *testing.T) *fakeAuth {
	t.Helper()

	f := &fakeAuth{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", f.discovery)
	mux.HandleFunc("GET /jwks", f.keys)
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("POST /revoke", f.revoke)
	f.server = httptest.NewServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeAuth) discovery(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("x-request-id", requestID001)
	if status := f.current().discoveryStatus; status != 0 {
		writeJSON(w, status, map[string]string{"detail": leakedToken})
		return
	}
	document := map[string]any{
		"issuer":                                f.server.URL,
		"authorization_endpoint":                f.server.URL + "/authorize",
		"token_endpoint":                        f.server.URL + "/token",
		"jwks_uri":                              f.server.URL + "/jwks",
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"revocation_endpoint":                   f.server.URL + "/revoke",
	}
	if f.current().noRevocation {
		delete(document, "revocation_endpoint")
	}
	writeJSON(w, http.StatusOK, document)
}

func (f *fakeAuth) keys(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("x-request-id", requestID001)
	sc := f.current()
	if sc.keysStatus != 0 {
		writeJSON(w, sc.keysStatus, map[string]string{"detail": leakedToken})
		return
	}
	if sc.keysBody != "" {
		_, _ = w.Write([]byte(sc.keysBody))
		return
	}
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{
		Keys: []jose.JSONWebKey{
			{
				Key:       &testKeyOnce().PublicKey,
				KeyID:     keyID001,
				Algorithm: string(jose.RS256),
				Use:       "sig",
			},
		},
	})
}

func (f *fakeAuth) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if r.PostForm.Get("grant_type") == "refresh_token" {
		f.refresh(w, r)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenForms = append(f.tokenForms, r.PostForm)
	sc := f.scenario

	w.Header().Set("x-request-id", requestID001)
	if sc.tokenRedirect != "" {
		w.Header().Set("Location", f.server.URL+sc.tokenRedirect)
		w.WriteHeader(http.StatusTemporaryRedirect)
		return
	}
	if sc.tokenBody != "" {
		w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
		_, _ = w.Write([]byte(sc.tokenBody))
		return
	}
	if sc.tokenError != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error":             sc.tokenError,
			"error_description": leakedToken,
		})
		return
	}
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if challenge != f.challenge || r.PostForm.Get("code") != codeValue {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}

	f.issued++
	f.idToken = f.signIDToken(sc, r.PostForm.Get("client_id"))
	refresh := fmt.Sprintf("refresh_%03d", f.issued)
	if sc.noRefreshToken {
		refresh = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  fmt.Sprintf("access_%03d", f.issued),
		"refresh_token": refresh,
		"token_type":    "Bearer",
		"expires_in":    cmp.Or(sc.expiresIn, 3600),
		"scope":         cmp.Or(sc.scope, fullScope),
		"id_token":      f.idToken,

		"earliest_refresh_at": sc.earliestRefresh,
	})
}

func (f *fakeAuth) refresh(w http.ResponseWriter, r *http.Request) {
	sc := f.current()
	if sc.refreshGate != nil {
		sc.refreshReached <- struct{}{}
		<-sc.refreshGate
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenForms = append(f.tokenForms, r.PostForm)
	w.Header().Set("x-request-id", requestID001)
	if sc.refreshStatus != 0 {
		writeJSON(w, sc.refreshStatus, map[string]string{
			"error":             sc.refreshError,
			"error_description": leakedToken,
		})
		return
	}
	if sc.refreshBody != "" {
		_, _ = w.Write([]byte(sc.refreshBody))
		return
	}
	if r.PostForm.Get("refresh_token") != fmt.Sprintf("refresh_%03d", f.issued) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "refresh_token_reused"})
		return
	}
	f.issued++
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":        fmt.Sprintf("access_%03d", f.issued),
		"refresh_token":       fmt.Sprintf("refresh_%03d", f.issued),
		"token_type":          "Bearer",
		"expires_in":          3600,
		"scope":               cmp.Or(sc.refreshScope, fullScope),
		"earliest_refresh_at": sc.earliestRefresh,
	})
}

func (f *fakeAuth) revoke(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	attempt := len(f.revokeForms)
	f.revokeForms = append(f.revokeForms, r.PostForm)
	if attempt < len(f.scenario.revokeStatuses) {
		w.WriteHeader(f.scenario.revokeStatuses[attempt])
	}
}

func (f *fakeAuth) signIDToken(sc scenario, clientID string) string {
	key, keyID := testKeyOnce(), keyID001
	if sc.foreignKey {
		key, keyID = otherKeyOnce(), keyID002
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{
			Algorithm: jose.RS256,
			Key: jose.JSONWebKey{
				Key:   key,
				KeyID: keyID,
			},
		},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if err != nil {
		panic(err)
	}

	expiry := fixedNow.Add(time.Hour)
	if sc.expired {
		expiry = fixedNow.Add(-time.Hour)
	}
	claims := map[string]any{
		"iss":            cmp.Or(sc.issuer, f.server.URL),
		"sub":            cmp.Or(sc.subject, subject001),
		"aud":            []string{cmp.Or(sc.audience, clientID)},
		"nonce":          cmp.Or(sc.nonce, f.nonce),
		"iat":            jwt.NewNumericDate(fixedNow.Add(-time.Minute)),
		"exp":            jwt.NewNumericDate(expiry),
		"email":          email001,
		"email_verified": true,
		"name":           name001,
	}
	if sc.noSubject {
		claims["sub"] = ""
	}
	if sc.extraAudience != "" {
		claims["aud"] = []string{clientID, sc.extraAudience}
	}
	if sc.authorizedParty != "" {
		claims["azp"] = sc.authorizedParty
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		panic(err)
	}
	return raw
}

func (f *fakeAuth) set(sc scenario) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scenario = sc
}

func (f *fakeAuth) remember(nonce string, challenge string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nonce = nonce
	f.challenge = challenge
}

func (f *fakeAuth) requests() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.tokenForms)
}

func (f *fakeAuth) revocations() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.revokeForms)
}

func (f *fakeAuth) lastIDToken() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.idToken
}

func (f *fakeAuth) current() scenario {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.scenario
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestAuth_SignIn_ShouldRejectTheSignInAndSaveNothing(t *testing.T) {
	tests := []struct {
		name       string
		scenario   scenario
		wantErr    error
		wantTokens int
	}{
		{
			name:       "should stop when the user denies access",
			scenario:   scenario{callbackError: "access_denied"},
			wantErr:    ErrAccessDenied,
			wantTokens: 0,
		},
		{
			name:       "should stop on another authorization error",
			scenario:   scenario{callbackError: "server_error"},
			wantErr:    ErrAuthorizationFailed,
			wantTokens: 0,
		},
		{
			name:       "should treat a registration without an issued client id as incomplete",
			scenario:   scenario{},
			wantErr:    ErrRegistrationIncomplete,
			wantTokens: 0,
		},
		{
			name:       "should not accept the dynamic client id as the issued one",
			scenario:   scenario{callbackClientID: "dynamic_agent_client"},
			wantErr:    ErrRegistrationIncomplete,
			wantTokens: 0,
		},
		{
			name: "should discard a code the server rejects",
			scenario: scenario{
				callbackClientID: clientID001,
				tokenError:       "invalid_grant",
			},
			wantErr:    ErrCodeRejected,
			wantTokens: 1,
		},
		{
			name: "should reject an access token lifetime that is out of range",
			scenario: scenario{
				callbackClientID: clientID001,
				expiresIn:        1 << 40,
			},
			wantErr:    ErrInvalidTokenResponse,
			wantTokens: 1,
		},
		{
			name: "should reject an access token lifetime of zero or less",
			scenario: scenario{
				callbackClientID: clientID001,
				expiresIn:        -1,
			},
			wantErr:    ErrInvalidTokenResponse,
			wantTokens: 1,
		},
		{
			name: "should reject an access token lifetime just over a day",
			scenario: scenario{
				callbackClientID: clientID001,
				expiresIn:        86401,
			},
			wantErr:    ErrInvalidTokenResponse,
			wantTokens: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.scenario)

			_, err := h.signIn()

			require.ErrorIs(t, err, tt.wantErr)
			require.Len(t, h.fake.requests(), tt.wantTokens)
			h.requireNothingSaved()
		})
	}
}

func TestAuth_SignIn_ShouldKeepTheSavedAccountOnMismatch(t *testing.T) {
	tests := []struct {
		name       string
		scenario   scenario
		wantErr    error
		wantTokens int
	}{
		{
			name:       "should reject a callback that names another client",
			scenario:   scenario{callbackClientID: clientID002},
			wantErr:    ErrClientMismatch,
			wantTokens: 1,
		},
		{
			name:       "should reject a different account",
			scenario:   scenario{subject: subject002},
			wantErr:    ErrAccountMismatch,
			wantTokens: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, newRegistration())
			saved, err := h.signIn()
			require.NoError(t, err)
			before := h.credentialsOf(saved)
			recordsBefore := h.records.all()

			h.fake.set(tt.scenario)
			_, err = h.signIn()

			require.ErrorIs(t, err, tt.wantErr)
			require.Len(t, h.fake.requests(), tt.wantTokens)
			require.Equal(t, before, h.credentialsOf(saved))
			require.Equal(t, recordsBefore, h.records.all())
		})
	}
}

func TestAuth_SignIn_ShouldRevokeTheSessionOfAnotherAccount(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)

	h.fake.set(scenario{subject: subject002})
	_, err = h.signIn()

	require.ErrorIs(t, err, ErrAccountMismatch)
	require.Equal(t, []url.Values{
		{
			"token":           {"refresh_002"},
			"token_type_hint": {"refresh_token"},
			"client_id":       {clientID001},
		},
	}, h.fake.revocations())
}

func TestAuth_SignIn_ShouldSayWhenAnotherAccountMayStayOpen(t *testing.T) {
	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)

	h.fake.set(scenario{
		subject:        subject002,
		revokeStatuses: []int{http.StatusBadRequest},
	})
	_, err = h.signIn()

	require.ErrorIs(t, err, ErrAccountMismatch)
	require.ErrorIs(t, err, ErrRequestRejected)
}

func TestAuth_SignIn_ShouldDescribeARefusedCodeWithoutItsBody(t *testing.T) {
	tests := []struct {
		name     string
		scenario scenario
		wantErr  error
		wantText string
	}{
		{
			name: "should keep the status, code and request id when the server refuses",
			scenario: scenario{
				callbackClientID: clientID001,
				tokenError:       "invalid_client",
			},
			wantErr: ResponseError{
				Status:    http.StatusBadRequest,
				Code:      "invalid_client",
				RequestID: requestID001,
			},
			wantText: `signing in to ChatGPT: exchanging code: the server answered 400, ` +
				`code "invalid_client", request id "req_001"`,
		},
		{
			name: "should drop a body that cannot be parsed",
			scenario: scenario{
				callbackClientID: clientID001,
				tokenBody:        "access_token=" + leakedToken + "%zz",
			},
			wantErr:  ErrInvalidTokenResponse,
			wantText: "signing in to ChatGPT: exchanging code: invalid token response",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.scenario)

			_, err := h.signIn()

			require.ErrorIs(t, err, tt.wantErr)
			require.EqualError(t, err, tt.wantText)
			h.requireNothingSaved()
		})
	}
}

func TestAuth_SignIn_ShouldNotResendTheCodeToARedirect(t *testing.T) {
	sc := newRegistration()
	sc.tokenRedirect = "/token"
	h := newHarness(t, sc)

	_, err := h.signIn()

	require.ErrorIs(t, err, ResponseError{
		Status:    http.StatusTemporaryRedirect,
		RequestID: requestID001,
	})
	require.Len(t, h.fake.requests(), 1)
	h.requireNothingSaved()
}
