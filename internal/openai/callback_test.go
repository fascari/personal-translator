package openai

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func statusOf(t *testing.T, target string) int {
	t.Helper()

	return statusOfMethod(t, http.MethodGet, target)
}

func statusOfMethod(t *testing.T, method string, target string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, target, nil)
	require.NoError(t, err)
	resp, err := http.DefaultTransport.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	return resp.StatusCode
}

func TestLoopback_ShouldAcceptOnlyTheFirstCallback(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)

	first := statusOf(t, lb.redirectURI+"?code=code_001&state=state_001")
	second := statusOf(t, lb.redirectURI+"?code=code_002&state=state_001")
	query, err := lb.Wait(t.Context())

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, first)
	require.Equal(t, http.StatusNotFound, second)
	require.Equal(t, url.Values{"code": {"code_001"}, "state": {"state_001"}}, query)
}

func TestLoopback_ShouldListenOnTheIPv4LoopbackOnly(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)

	require.Equal(t, "127.0.0.1", lb.addr.IP.String())
	require.NotZero(t, lb.addr.Port)
	require.True(t, strings.HasPrefix(lb.redirectURI, "http://127.0.0.1:"), lb.redirectURI)
	require.True(t, strings.HasSuffix(lb.redirectURI, "/auth/callback"), lb.redirectURI)
}

func TestLoopback_ShouldIgnoreOtherPaths(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)
	base := strings.TrimSuffix(lb.redirectURI, "/auth/callback")

	other := statusOf(t, base+"/favicon.ico")
	callback := statusOf(t, lb.redirectURI+"?code=code_001&state=state_001")

	require.Equal(t, http.StatusNotFound, other)
	require.Equal(t, http.StatusOK, callback)
}

func TestLoopback_ShouldKeepTheCodeOutOfWhatTheBrowserPassesOn(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, lb.redirectURI+"?code=code_001&state=state_001", nil)
	require.NoError(t, err)
	resp, err := http.DefaultTransport.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	require.Equal(t, "no-referrer", resp.Header.Get("Referrer-Policy"))
	require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
}

func TestLoopback_Wait_ShouldReturnWhenTheListenerStops(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)
	require.NoError(t, lb.server.Close())

	_, err = lb.Wait(t.Context())

	require.ErrorIs(t, err, errLoopbackStopped)
}

func TestLoopback_ShouldKeepWaitingAfterARequestThatIsNotTheCallback(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		query      string
		wantStatus int
	}{
		{
			name:       "should refuse a forged state",
			method:     http.MethodGet,
			query:      "?code=forged&state=forged",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "should refuse a missing state",
			method:     http.MethodGet,
			query:      "?error=access_denied",
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "should refuse HEAD",
			method:     http.MethodHead,
			query:      "?code=code_001&state=state_001",
			wantStatus: http.StatusMethodNotAllowed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lb, err := listen(t.Context(), "state_001")
			require.NoError(t, err)
			t.Cleanup(lb.Close)

			refused := statusOfMethod(t, tt.method, lb.redirectURI+tt.query)
			accepted := statusOf(t, lb.redirectURI+"?code=code_001&state=state_001")
			query, err := lb.Wait(t.Context())

			require.NoError(t, err)
			require.Equal(t, tt.wantStatus, refused)
			require.Equal(t, http.StatusOK, accepted)
			require.Equal(t, "code_001", query.Get("code"))
		})
	}
}

func TestLoopback_ShouldRefuseASecondCallbackAfterWait(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)
	require.Equal(t, http.StatusOK, statusOf(t, lb.redirectURI+"?code=code_001&state=state_001"))
	_, err = lb.Wait(t.Context())
	require.NoError(t, err)

	require.Equal(t, http.StatusNotFound, statusOf(t, lb.redirectURI+"?code=code_002&state=state_001"))
}

func TestLoopback_ServeEntrance_ShouldRedirectOnlyOnce(t *testing.T) {
	lb, err := listen(t.Context(), "state_001")
	require.NoError(t, err)
	t.Cleanup(lb.Close)
	entrance := lb.serveEntrance("https://auth.example.com/authorize?id_token_hint=" + leakedToken)

	head := statusOfMethod(t, http.MethodHead, entrance)
	first := statusOf(t, entrance)
	second := statusOf(t, entrance)

	require.NotContains(t, entrance, leakedToken)
	require.Equal(t, http.StatusMethodNotAllowed, head)
	require.Equal(t, http.StatusFound, first)
	require.Equal(t, http.StatusNotFound, second)
}
