package desktop

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/database"
	"github.com/fascari/personal-translator/internal/ollama"
	"github.com/fascari/personal-translator/internal/settings"
)

var (
	//go:embed testdata/ollama_stream.ndjson
	ollamaStream []byte
)

type (
	fakeOllamaServer struct{}
)

func (fakeOllamaServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/version":
		_, _ = io.WriteString(w, `{"version":"0.14.1"}`)
	case "/api/tags":
		_, _ = io.WriteString(w, `{"models":[{"name":"Model A"},{"name":"Model B"}]}`)
	case "/api/chat":
		_, _ = w.Write(ollamaStream)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()

	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), databaseFile))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return db
}

func ollamaAt(t *testing.T, address string) ollamaAccess {
	t.Helper()
	return ollamaIn(openDatabase(t), address)
}

func ollamaIn(db *sql.DB, address string) ollamaAccess {
	return ollamaAccess{
		preferences: settings.New(db),
		connections: connection.NewStore(db, func() time.Time {
			return savedAt
		}),
		defaultAddress: address,
	}
}

func runningOllama(t *testing.T) ollamaAccess {
	t.Helper()

	server := httptest.NewServer(fakeOllamaServer{})
	t.Cleanup(server.Close)
	return ollamaAt(t, server.URL)
}

func stoppedOllamaAccess(t *testing.T) ollamaAccess {
	t.Helper()

	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	return ollamaAt(t, server.URL)
}

func TestOllamaAccess_List_ShouldAskTheServerOnlyWhenConnected(t *testing.T) {
	running := runningOllama(t)
	stopped := stoppedOllamaAccess(t)
	before, err := running.List(t.Context())
	require.NoError(t, err)
	require.NoError(t, running.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, stopped.connections.Save(t.Context(), ollamaConnection()))

	connected, err := running.List(t.Context())
	require.NoError(t, err)
	notRunning, err := stopped.List(t.Context())
	require.NoError(t, err)

	require.Empty(t, before)
	require.Equal(t, []ConnectionDTO{
		{
			ID:       "ollama",
			Provider: "ollama",
			Label:    running.defaultAddress,
			Status:   "connected",
		},
	}, connected)
	require.Equal(t, []ConnectionDTO{
		{
			ID:       "ollama",
			Provider: "ollama",
			Label:    stopped.defaultAddress,
			Status:   "not_running",
		},
	}, notRunning)
}

func TestOllamaAccess_List_ShouldPreferTheSavedAddress(t *testing.T) {
	access := stoppedOllamaAccess(t)
	server := httptest.NewServer(fakeOllamaServer{})
	t.Cleanup(server.Close)
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))
	require.NoError(t, access.preferences.SaveOllamaAddress(t.Context(), server.URL))

	got, err := access.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []ConnectionDTO{
		{
			ID:       "ollama",
			Provider: "ollama",
			Label:    server.URL,
			Status:   "connected",
		},
	}, got)
}

func TestOllamaAccess_List_ShouldStillShowAConnectionWithAnUnusableAddress(t *testing.T) {
	access := ollamaAt(t, "ftp://example.com")
	require.NoError(t, access.connections.Save(t.Context(), ollamaConnection()))

	got, err := access.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []ConnectionDTO{
		{
			ID:       "ollama",
			Provider: "ollama",
			Status:   "not_running",
		},
	}, got)
}

func TestOllamaFailure_ShouldReachTheUserInPlainWords(t *testing.T) {
	const notRunning = "The provider is not running."

	tests := []struct {
		name string
		err  error
		kind string
		want string
	}{
		{
			name: "should say that it is not running",
			err:  ollama.ErrNotRunning,
			kind: "not_running",
			want: notRunning,
		},
		{
			name: "should say that a silent server is not running",
			err:  fmt.Errorf("%w: %w", ollama.ErrNotRunning, context.DeadlineExceeded),
			kind: "not_running",
			want: notRunning,
		},
		{
			name: "should say that an address is not usable",
			err:  ollama.ErrInvalidHost,
			kind: "not_running",
			want: notRunning,
		},
		{
			name: "should not call another server Ollama",
			err:  ollama.ErrUnreadable,
			kind: "not_running",
			want: notRunning,
		},
		{
			name: "should say that there is no model",
			err:  ollama.ErrNoModel,
			kind: "no_model",
			want: "The provider has no model to translate with.",
		},
		{
			name: "should explain text the model cannot take",
			err:  ollama.ErrRequestRejected,
			kind: "other",
			want: "The model could not take this text. It may be too long.",
		},
		{
			name: "should explain an outage",
			err:  ollama.ErrUnavailable,
			kind: "other",
			want: "The provider can't be reached right now. Try again in a moment.",
		},
		{
			name: "should explain a model that failed",
			err:  ollama.ErrFailed,
			kind: "other",
			want: "The connection dropped before the result was complete. Try again.",
		},
		{
			name: "should explain a cut answer",
			err:  ollama.ErrIncomplete,
			kind: "other",
			want: "The model stopped before the end, so the partial result was discarded. Try again.",
		},
		{
			name: "should explain a dropped stream",
			err:  ollama.ErrInterrupted,
			kind: "other",
			want: "The connection dropped before the result was complete. Try again.",
		},
		{
			name: "should keep an unknown cause generic",
			err:  errors.New("database is locked"),
			kind: "other",
			want: "The translation could not be completed. Try again.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := translationFailure(ollamaFailure(fmt.Errorf("asking: %w", tt.err)))

			require.Equal(t, TranslationFailureDTO{
				Kind:    tt.kind,
				Message: tt.want,
			}, got)
		})
	}
}

func TestOllamaGenerator_ShouldReportAStoppedServer(t *testing.T) {
	h := newTranslationHarness(ollamaGenerator{access: stoppedOllamaAccess(t)}, true)

	got := h.service.Translate(t.Context(), translationRequest())

	require.Equal(t, TranslationDTO{
		Failure: &TranslationFailureDTO{
			Kind:    "not_running",
			Message: "The provider is not running.",
		},
	}, got)
	require.NotContains(t, h.logs.String(), sourceText)
}
