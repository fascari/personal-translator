package openai

import (
	"context"
	"embed"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	accessToken001 = "access_001"
)

var (
	//go:embed testdata
	responseFiles embed.FS
)

type (
	recordedRequest struct {
		method string
		path   string
		header http.Header
		body   string
	}

	fakeResponses struct {
		server       *httptest.Server
		modelsStatus int
		modelsBody   string
		status       int
		body         string
		abort        bool
		stall        bool

		rejectedAt     string
		rejectedTokens []string

		mu       sync.Mutex
		received []recordedRequest
	}
)

func responseFile(t *testing.T, name string) string {
	t.Helper()

	content, err := responseFiles.ReadFile("testdata/" + name)
	require.NoError(t, err)
	return string(content)
}

func newFakeResponses(t *testing.T) *fakeResponses {
	t.Helper()

	f := &fakeResponses{
		modelsStatus: http.StatusOK,
		modelsBody:   responseFile(t, "models.json"),
		status:       http.StatusOK,
		body:         responseFile(t, "stream_completed.sse"),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", f.models)
	mux.HandleFunc("POST /v1/responses", f.responses)
	f.server = httptest.NewTLSServer(mux)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeResponses) models(w http.ResponseWriter, r *http.Request) {
	f.record(r)
	w.Header().Set("x-request-id", requestID001)
	if f.rejects(r) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":"SECRET-VALUE"}`)
		return
	}
	w.WriteHeader(f.modelsStatus)
	_, _ = io.WriteString(w, f.modelsBody)
}

func (f *fakeResponses) responses(w http.ResponseWriter, r *http.Request) {
	f.record(r)
	w.Header().Set("x-request-id", requestID001)
	if f.rejects(r) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"detail":"SECRET-VALUE"}`)
		return
	}
	if f.status == http.StatusOK {
		w.Header().Set("Content-Type", "text/event-stream")
	}
	if f.status == http.StatusTemporaryRedirect {
		w.Header().Set("Location", "/v1/responses")
	}
	w.WriteHeader(f.status)
	_, _ = io.WriteString(w, f.body)
	_ = http.NewResponseController(w).Flush()
	if f.stall {
		<-r.Context().Done()
	}
	if f.abort {
		panic(http.ErrAbortHandler)
	}
}

func (f *fakeResponses) rejects(r *http.Request) bool {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return r.URL.Path == f.rejectedAt && slices.Contains(f.rejectedTokens, token)
}

func (f *fakeResponses) record(r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.received = append(f.received, recordedRequest{
		method: r.Method,
		path:   r.URL.Path,
		header: r.Header.Clone(),
		body:   string(body),
	})
}

func (f *fakeResponses) requests() []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.received
}

func (f *fakeResponses) client(t *testing.T) *Responses {
	t.Helper()

	h := newHarness(t, newRegistration())
	_, err := h.signIn()
	require.NoError(t, err)
	return f.clientOf(h)
}

func (f *fakeResponses) clientOf(h *harness) *Responses {
	return NewResponses(ResponsesOptions{
		Session:    h.session,
		BaseURL:    f.server.URL + "/v1",
		HTTPClient: f.server.Client(),
	})
}

func (f *fakeResponses) calls() []string {
	requests := f.requests()
	calls := make([]string, 0, len(requests))
	for _, r := range requests {
		calls = append(calls, r.path+" "+r.header.Get("Authorization"))
	}
	return calls
}

func translationRequest() ResponseRequest {
	return ResponseRequest{
		Instructions: "Translate it.",
		Input:        "<text>Oi & tchau</text>",
	}
}

func ignoreDelta(ResponseDelta) {}

func TestResponses_Stream_ShouldStreamAndReturnTheCompletedText(t *testing.T) {
	fake := newFakeResponses(t)
	var deltas []ResponseDelta

	got, err := fake.client(t).Stream(t.Context(), translationRequest(), func(d ResponseDelta) {
		deltas = append(deltas, d)
	})

	require.NoError(t, err)
	require.Equal(t, Response{
		Text:        "Hey there",
		Model:       "Model A",
		InputTokens: 42,
	}, got)
	require.Equal(t, []ResponseDelta{
		{
			Model: "Model A",
			Text:  "Hey",
		},
		{
			Model: "Model A",
			Text:  " there",
		},
	}, deltas)
}

func TestResponses_Stream_ShouldSendOnlyWhatThePlanRouteAccepts(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "https://proxy.example.com/v1")
	t.Setenv("OPENAI_API_KEY", "sk-env")
	t.Setenv("OPENAI_ORG_ID", "org_env")
	t.Setenv("OPENAI_PROJECT_ID", "proj_env")
	fake := newFakeResponses(t)

	_, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.NoError(t, err)
	requests := fake.requests()
	require.Len(t, requests, 2)
	require.Equal(t, "GET /v1/models", requests[0].method+" "+requests[0].path)
	require.Equal(t, "POST /v1/responses", requests[1].method+" "+requests[1].path)
	require.JSONEq(t, responseFile(t, "response_request.json"), requests[1].body)
	for _, request := range requests {
		require.Equal(t, []string{"Bearer " + accessToken001}, request.header.Values("Authorization"))
		require.Empty(t, request.header.Values("OpenAI-Organization"))
		require.Empty(t, request.header.Values("OpenAI-Project"))
	}
}

func TestResponses_Stream_ShouldFailWithoutACompletedResponse(t *testing.T) {
	tests := []struct {
		name    string
		stream  string
		abort   bool
		wantErr error
	}{
		{
			name:    "should report a usage limit reached halfway",
			stream:  "stream_usage_limit.sse",
			wantErr: ErrUsageLimit,
		},
		{
			name:    "should report a rate limit reached halfway",
			stream:  "stream_rate_limit.sse",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report an incomplete response",
			stream:  "stream_incomplete.sse",
			wantErr: ErrIncomplete,
		},
		{
			name:    "should report an error event",
			stream:  "stream_error.sse",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report an error event with a nested error",
			stream:  "stream_nested_error.sse",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report a refusal",
			stream:  "stream_refused.sse",
			wantErr: ErrRefused,
		},
		{
			name:    "should report a dropped connection",
			stream:  "stream_unfinished.sse",
			abort:   true,
			wantErr: ErrInterrupted,
		},
		{
			name:    "should report a stream that ends early",
			stream:  "stream_unfinished.sse",
			wantErr: ErrInterrupted,
		},
		{
			name:    "should report an event it cannot decode",
			stream:  "stream_garbled.sse",
			wantErr: ErrInterrupted,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeResponses(t)
			fake.body = responseFile(t, tt.stream)
			fake.abort = tt.abort

			got, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

			require.ErrorIs(t, err, tt.wantErr)
			require.ErrorContains(t, err, requestID001)
			require.NotContains(t, err.Error(), leakedToken)
			require.Empty(t, got)
			require.Len(t, fake.requests(), 2)
		})
	}
}

func TestResponses_Stream_ShouldDescribeABrokenStreamWithoutQuotingIt(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_garbled.sse")

	_, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.EqualError(t, err, `asking model-a: the response stream was interrupted: *json.SyntaxError: the server answered 200, code "", request id "req_001"`)
}

func TestResponses_Stream_ShouldSayWhyAResponseIsIncomplete(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_incomplete.sse")

	_, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorContains(t, err, "max_output_tokens")
}

func TestNewResponses_ShouldAskThePublicAPIForTwoMinutesAtMost(t *testing.T) {
	client := NewResponses(ResponsesOptions{})

	require.Equal(t, "https://api.openai.com/v1", client.baseURL)
	require.Equal(t, 2*time.Minute, client.timeout)
}

func TestResponses_Stream_ShouldClassifyARefusedRequestAndNotRepeatIt(t *testing.T) {
	const detail = `{"detail":"SECRET-VALUE"}`

	tests := []struct {
		name    string
		status  int
		body    string
		code    string
		wantErr error
	}{
		{
			name:    "should report a bare 403 as not allowed",
			status:  http.StatusForbidden,
			body:    detail,
			wantErr: ErrNotAllowed,
		},
		{
			name:    "should report a bare 503 as unavailable",
			status:  http.StatusServiceUnavailable,
			body:    detail,
			wantErr: ErrUnavailable,
		},
		{
			name:    "should tell the usage limit from other 429 answers",
			status:  http.StatusTooManyRequests,
			body:    `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"SECRET-VALUE"}}`,
			code:    "subscription_sharing_usage_limit_exceeded",
			wantErr: ErrUsageLimit,
		},
		{
			name:    "should report a plain rate limit as unavailable",
			status:  http.StatusTooManyRequests,
			body:    `{"error":{"code":"rate_limit_exceeded","message":"SECRET-VALUE"}}`,
			code:    "rate_limit_exceeded",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report a user who is not eligible",
			status:  http.StatusBadRequest,
			body:    `{"error":{"code":"subscription_sharing_user_not_eligible"}}`,
			code:    "subscription_sharing_user_not_eligible",
			wantErr: ErrNotAllowed,
		},
		{
			name:    "should report user data that is unavailable",
			status:  http.StatusBadRequest,
			body:    `{"error":{"code":"subscription_sharing_user_unavailable"}}`,
			code:    "subscription_sharing_user_unavailable",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should report usage that cannot be checked as unavailable",
			status:  http.StatusServiceUnavailable,
			body:    `{"error":{"code":"subscription_sharing_usage_unavailable","message":"SECRET-VALUE"}}`,
			code:    "subscription_sharing_usage_unavailable",
			wantErr: ErrUnavailable,
		},
		{
			name:    "should not blame the account for a wrong route",
			status:  http.StatusForbidden,
			body:    `{"error":{"code":"subscription_sharing_route_not_supported","message":"SECRET-VALUE"}}`,
			code:    "subscription_sharing_route_not_supported",
			wantErr: ErrRequestRejected,
		},
		{
			name:    "should not blame the account for a missing scope",
			status:  http.StatusForbidden,
			body:    `{"error":{"code":"chatpass_v2_scope_not_authorized","message":"SECRET-VALUE"}}`,
			code:    "chatpass_v2_scope_not_authorized",
			wantErr: ErrRequestRejected,
		},
		{
			name:    "should not blame the account for a broken permission",
			status:  http.StatusForbidden,
			body:    `{"error":{"code":"chatpass_v2_invalid_authorization_context","message":"SECRET-VALUE"}}`,
			code:    "chatpass_v2_invalid_authorization_context",
			wantErr: ErrRequestRejected,
		},
		{
			name:    "should report any other answer as rejected",
			status:  http.StatusBadRequest,
			body:    `{"error":{"code":"subscription_sharing_unsupported_capability","message":"SECRET-VALUE"}}`,
			code:    "subscription_sharing_unsupported_capability",
			wantErr: ErrRequestRejected,
		},
		{
			name:    "should not follow a redirect with the text",
			status:  http.StatusTemporaryRedirect,
			body:    "",
			wantErr: ErrRequestRejected,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeResponses(t)
			fake.status = tt.status
			fake.body = tt.body

			got, err := fake.client(t).Stream(t.Context(), translationRequest(), ignoreDelta)

			require.ErrorIs(t, err, tt.wantErr)
			require.NotContains(t, err.Error(), leakedToken)
			failure, ok := errors.AsType[ResponseError](err)
			require.True(t, ok)
			require.Equal(t, ResponseError{
				Status:    tt.status,
				Code:      tt.code,
				RequestID: requestID001,
			}, failure)
			require.Empty(t, got)
			require.Len(t, fake.requests(), 2)
		})
	}
}

func TestResponses_Stream_ShouldStopWithItsDeadline(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_unfinished.sse")
	fake.stall = true
	client := fake.client(t)
	client.timeout = 250 * time.Millisecond

	_, err := client.Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.Len(t, fake.requests(), 2)
}

func TestResponses_Stream_ShouldStopWithItsContext(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_unfinished.sse")
	fake.stall = true
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	_, err := fake.client(t).Stream(ctx, translationRequest(), func(ResponseDelta) {
		cancel()
	})

	require.ErrorIs(t, err, context.Canceled)
	require.Len(t, fake.requests(), 2)
}

func TestResponses_Stream_ShouldStopWhenTheAccountSignsOut(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_unfinished.sse")
	fake.stall = true
	h := newHarness(t, newRegistration())
	account, err := h.signIn()
	require.NoError(t, err)
	client := NewResponses(ResponsesOptions{
		Session:    h.session,
		BaseURL:    fake.server.URL + "/v1",
		HTTPClient: fake.server.Client(),
	})

	var signOutErr error
	_, err = client.Stream(t.Context(), translationRequest(), func(ResponseDelta) {
		signOutErr = h.session.SignOut(t.Context(), account.ConnectionID)
	})

	require.NoError(t, signOutErr)
	require.ErrorIs(t, err, ErrSignInRequired)
	require.ErrorIs(t, err, errSignedOut)
}

func TestResponses_Stream_ShouldReportAnUnreachableServer(t *testing.T) {
	fake := newFakeResponses(t)
	client := fake.client(t)
	fake.server.Close()

	_, err := client.Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrUnavailable)
}

func TestResponses_Stream_ShouldSendNothingWithoutAnAccount(t *testing.T) {
	fake := newFakeResponses(t)
	client := NewResponses(ResponsesOptions{
		Session:    newHarness(t, newRegistration()).session,
		BaseURL:    fake.server.URL + "/v1",
		HTTPClient: fake.server.Client(),
	})

	_, err := client.Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrSignInRequired)
	require.Empty(t, fake.requests())
}

func renewedCredentials(h *harness) credentials {
	return credentials{
		ClientID:  clientID001,
		Subject:   subject001,
		Identity:  h.fake.lastIDToken(),
		Access:    "access_002",
		Refresh:   "refresh_002",
		Type:      "Bearer",
		Scopes:    strings.Fields(fullScope),
		ExpiresAt: fixedNow.Add(time.Hour),
		SavedAt:   fixedNow,
	}
}

func TestResponses_Stream_ShouldRenewARejectedTokenAndAskOnce(t *testing.T) {
	for _, path := range []string{"/v1/models", "/v1/responses"} {
		t.Run("should recover when the token is rejected at "+path, func(t *testing.T) {
			fake := newFakeResponses(t)
			fake.rejectedAt = path
			fake.rejectedTokens = []string{accessToken001}
			h, account := newSignedIn(t, newRegistration())

			got, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), ignoreDelta)

			require.NoError(t, err)
			require.Equal(t, Response{
				Text:        "Hey there",
				Model:       "Model A",
				InputTokens: 42,
			}, got)
			calls := fake.calls()
			require.Equal(t, []string{
				"/v1/models Bearer access_002",
				"/v1/responses Bearer access_002",
			}, calls[len(calls)-2:])
			require.Equal(t, path+" Bearer "+accessToken001, calls[len(calls)-3])
			require.Len(t, h.fake.requests(), 2)
			require.Equal(t, renewedCredentials(h), h.credentialsOf(account))
			h.requireListed(account)
		})
	}
}

func TestResponses_Stream_ShouldAskForASignInOnceAccessIsRevoked(t *testing.T) {
	fake := newFakeResponses(t)
	fake.rejectedAt = "/v1/models"
	fake.rejectedTokens = []string{accessToken001}
	h, account := newSignedIn(t, newRegistration())
	idToken := h.fake.lastIDToken()
	h.fake.set(scenario{
		refreshStatus: http.StatusBadRequest,
		refreshError:  "invalid_grant",
	})

	_, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrSignInRequired)
	require.NotContains(t, err.Error(), leakedToken)
	require.Equal(t, []string{"/v1/models Bearer " + accessToken001}, fake.calls())
	require.Equal(t, credentials{
		ClientID: clientID001,
		Subject:  subject001,
		Identity: idToken,
		SavedAt:  fixedNow,
	}, h.credentialsOf(account))
	h.requireListed(needingSignIn(account))
}

func TestResponses_Stream_ShouldAskForASignInWhenANewTokenIsRejectedToo(t *testing.T) {
	fake := newFakeResponses(t)
	fake.rejectedAt = "/v1/models"
	fake.rejectedTokens = []string{accessToken001, "access_002"}
	h, account := newSignedIn(t, newRegistration())

	_, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrSignInRequired)
	require.NotContains(t, err.Error(), leakedToken)
	require.Equal(t, []string{
		"/v1/models Bearer " + accessToken001,
		"/v1/models Bearer access_002",
	}, fake.calls())
	require.Equal(t, renewedCredentials(h), h.credentialsOf(account))
	h.requireListed(needingSignIn(account))
}

func TestResponses_Stream_ShouldReportARejectionItCouldNotSave(t *testing.T) {
	fake := newFakeResponses(t)
	fake.rejectedAt = "/v1/models"
	fake.rejectedTokens = []string{accessToken001, "access_002"}
	h, account := newSignedIn(t, newRegistration())
	h.records.saveErr = errRecords

	_, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrSignInRequired)
	require.ErrorIs(t, err, errRecords)
	require.Equal(t, renewedCredentials(h), h.credentialsOf(account))
	h.requireListed(account)
}

func TestResponses_Stream_ShouldKeepTheAccountWhenTheRenewalFailsForNow(t *testing.T) {
	fake := newFakeResponses(t)
	fake.rejectedAt = "/v1/models"
	fake.rejectedTokens = []string{accessToken001}
	h, account := newSignedIn(t, newRegistration())
	before := h.credentialsOf(account)
	h.fake.set(scenario{refreshStatus: http.StatusServiceUnavailable})

	_, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), ignoreDelta)

	require.ErrorIs(t, err, ErrUnavailable)
	require.NotErrorIs(t, err, ErrSignInRequired)
	require.Len(t, fake.requests(), 1)
	require.Equal(t, before, h.credentialsOf(account))
	h.requireListed(account)
}

func TestResponses_Stream_ShouldNotAskAgainAfterTextArrived(t *testing.T) {
	fake := newFakeResponses(t)
	fake.body = responseFile(t, "stream_invalid_user.sse")
	h, account := newSignedIn(t, newRegistration())
	var deltas []ResponseDelta

	_, err := fake.clientOf(h).Stream(t.Context(), translationRequest(), func(d ResponseDelta) {
		deltas = append(deltas, d)
	})

	require.ErrorIs(t, err, ErrInterrupted)
	require.NotErrorIs(t, err, ErrSignInRequired)
	require.NotContains(t, err.Error(), leakedToken)
	require.Equal(t, []ResponseDelta{
		{
			Model: "Model A",
			Text:  "Hey",
		},
	}, deltas)
	require.Len(t, fake.requests(), 2)
	require.Equal(t, renewedCredentials(h), h.credentialsOf(account))
	h.requireListed(account)
}
