package ollama

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	leaked = "SECRET-VALUE"
)

type (
	request struct {
		method string
		path   string
		body   string
	}

	fakeServer struct {
		tagsStatus int
		tags       []byte
		chatStatus int
		chat       []byte
		version    string

		mu       sync.Mutex
		received []request
	}
)

func newFakeServer() *fakeServer {
	return &fakeServer{
		tagsStatus: http.StatusOK,
		tags:       tagsFile,
		chatStatus: http.StatusOK,
		chat:       chatDone,
		version:    `{"version":"0.14.1"}`,
	}
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.received = append(f.received, request{
		method: r.Method,
		path:   r.URL.Path,
		body:   string(body),
	})
	f.mu.Unlock()

	switch r.URL.Path {
	case "/api/version":
		_, _ = io.WriteString(w, f.version)
	case "/api/tags":
		w.WriteHeader(f.tagsStatus)
		_, _ = w.Write(f.tags)
	case "/api/chat":
		w.WriteHeader(f.chatStatus)
		_, _ = w.Write(f.chat)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeServer) requests() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.received)
}

func startClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	host, err := ParseHost(server.URL)
	require.NoError(t, err)
	return New(Options{Host: host})
}

func stoppedClient(t *testing.T) *Client {
	t.Helper()

	server := httptest.NewServer(http.NotFoundHandler())
	host, err := ParseHost(server.URL)
	require.NoError(t, err)
	server.Close()
	return New(Options{Host: host})
}

func TestClient_Version_ShouldDetectARunningServer(t *testing.T) {
	version, err := startClient(t, newFakeServer()).Version(t.Context())

	require.NoError(t, err)
	require.Equal(t, "0.14.1", version)
}

func TestClient_Version_ShouldSayThatNothingIsRunning(t *testing.T) {
	_, err := stoppedClient(t).Version(t.Context())

	require.ErrorIs(t, err, ErrNotRunning)
}

func TestClient_Version_ShouldNotTakeAnotherServerForOllama(t *testing.T) {
	tests := []struct {
		name    string
		handler http.Handler
	}{
		{
			name: "should refuse a page",
			handler: &fakeServer{
				version: "<html>" + leaked + "</html>",
			},
		},
		{
			name: "should refuse an answer with no version",
			handler: &fakeServer{
				version: `{"name":"` + leaked + `"}`,
			},
		},
		{
			name:    "should refuse a server without the endpoint",
			handler: http.NotFoundHandler(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := startClient(t, tt.handler).Version(t.Context())

			require.ErrorIs(t, err, ErrUnreadable)
			require.NotContains(t, err.Error(), leaked)
		})
	}
}

func TestClient_ShouldNotFollowARedirectToAnotherServer(t *testing.T) {
	other := newFakeServer()
	target := httptest.NewServer(other)
	t.Cleanup(target.Close)
	client := startClient(t, http.RedirectHandler(target.URL+"/api/version", http.StatusTemporaryRedirect))

	_, err := client.Version(t.Context())

	require.Error(t, err)
	require.Empty(t, other.requests())
}

func TestClient_Version_ShouldNotWaitForASilentServer(t *testing.T) {
	client := startClient(t, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	client.lookupTimeout = 50 * time.Millisecond

	_, err := client.Version(t.Context())

	require.ErrorIs(t, err, ErrNotRunning)
}
