package desktop

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/connection"
	"github.com/fascari/personal-translator/internal/settings"
)

func ollamaServiceFor(access ollamaAccess, changes *int) *OllamaService {
	return NewOllamaService(OllamaOptions{
		Access: access,
		Logger: slog.New(slog.DiscardHandler),
		IsDevelopment: func() bool {
			return true
		},
		Changed: func() {
			*changes++
		},
	})
}

func savedOllama() connection.Connection {
	saved := ollamaConnection()
	saved.ID = "ollama"
	saved.ExternalID = "ollama"
	saved.CreatedAt = savedAt
	saved.UpdatedAt = savedAt
	return saved
}

func TestOllamaService_Connect_ShouldSaveALocalConnectionAndChooseItFirst(t *testing.T) {
	tests := []struct {
		name       string
		active     string
		wantActive string
	}{
		{
			name:       "should become active when nothing is",
			wantActive: "ollama",
		},
		{
			name:       "should leave another provider active",
			active:     "chatgpt",
			wantActive: "chatgpt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			access := runningOllama(t)
			require.NoError(t, access.preferences.SaveActiveProvider(t.Context(), tt.active))
			var changes int
			svc := ollamaServiceFor(access, &changes)

			require.NoError(t, svc.Connect(t.Context()))
			require.NoError(t, svc.Connect(t.Context()))

			saved, err := access.connections.List(t.Context())
			require.NoError(t, err)
			require.Equal(t, []connection.Connection{savedOllama()}, saved)
			preferences, err := access.preferences.Preferences(t.Context())
			require.NoError(t, err)
			require.Equal(t, settings.Preferences{ActiveProvider: tt.wantActive}, preferences)
			require.Equal(t, 2, changes)
		})
	}
}

func TestOllamaService_Connect_ShouldSaveNothingWithoutAServer(t *testing.T) {
	stopped := stoppedOllamaAccess(t)
	tests := []struct {
		name   string
		access ollamaAccess
		want   string
	}{
		{
			name:   "should say where it looked",
			access: stopped,
			want:   "Ollama isn't running at " + stopped.defaultAddress + ". Open Ollama and try again.",
		},
		{
			name:   "should point to Settings for an address that is not valid",
			access: ollamaAt(t, "ftp://example.com"),
			want:   "The Ollama address is not valid. Change it in Settings.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var changes int

			err := ollamaServiceFor(tt.access, &changes).Connect(t.Context())

			require.EqualError(t, err, tt.want)
			saved, err := tt.access.connections.List(t.Context())
			require.NoError(t, err)
			require.Empty(t, saved)
			require.Zero(t, changes)
		})
	}
}

func TestOllamaService_Disconnect_ShouldLeaveTheNextProviderToTheUser(t *testing.T) {
	access := runningOllama(t)
	var changes int
	svc := ollamaServiceFor(access, &changes)
	require.NoError(t, chatGPTRecords{store: access.connections}.Save(t.Context(), chatGPTAccount()))
	require.NoError(t, svc.Connect(t.Context()))

	require.NoError(t, svc.Disconnect(t.Context()))

	listed, err := access.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, listed)
	preferences, err := access.preferences.Preferences(t.Context())
	require.NoError(t, err)
	require.Empty(t, preferences)
	_, err = access.connections.Fetch(t.Context(), "CONN001")
	require.NoError(t, err)
	require.Equal(t, 2, changes)
}

func TestOllamaService_ShouldReportAWriteThatFailed(t *testing.T) {
	const disconnectFailed = "Ollama could not be disconnected. Try again."

	connect := (*OllamaService).Connect
	disconnect := (*OllamaService).Disconnect
	tests := []struct {
		name       string
		blocked    string
		call       func(*OllamaService, context.Context) error
		wantErr    string
		wantSaved  int
		wantActive string
	}{
		{
			name:    "should not connect without saving the connection",
			blocked: "INSERT ON connections",
			call:    connect,
			wantErr: "Ollama could not be connected. Try again.",
		},
		{
			name:      "should say that a connection was not selected",
			blocked:   "UPDATE ON settings",
			call:      connect,
			wantErr:   "Ollama is connected, but it could not be selected. Try again.",
			wantSaved: 1,
		},
		{
			name:       "should change nothing when the choice cannot be cleared",
			blocked:    "UPDATE ON settings",
			call:       disconnect,
			wantErr:    disconnectFailed,
			wantSaved:  1,
			wantActive: "ollama",
		},
		{
			name:      "should leave a connection the user can disconnect again",
			blocked:   "DELETE ON connections",
			call:      disconnect,
			wantErr:   disconnectFailed,
			wantSaved: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(fakeOllamaServer{})
			t.Cleanup(server.Close)
			db := openDatabase(t)
			access := ollamaIn(db, server.URL)
			var changes int
			svc := ollamaServiceFor(access, &changes)
			require.NoError(t, svc.Connect(t.Context()))
			require.NoError(t, svc.Disconnect(t.Context()))
			if tt.wantErr == disconnectFailed {
				require.NoError(t, svc.Connect(t.Context()))
			}
			_, err := db.ExecContext(t.Context(), `
				CREATE TRIGGER blocked BEFORE `+tt.blocked+`
				BEGIN SELECT RAISE(ABORT, 'blocked by the test'); END`)
			require.NoError(t, err)

			require.EqualError(t, tt.call(svc, t.Context()), tt.wantErr)

			saved, err := access.connections.List(t.Context())
			require.NoError(t, err)
			require.Len(t, saved, tt.wantSaved)
			preferences, err := access.preferences.Preferences(t.Context())
			require.NoError(t, err)
			require.Equal(t, tt.wantActive, preferences.ActiveProvider)
		})
	}
}

func TestOllamaService_Connect_ShouldKeepTheStatusOutOfAReleaseLog(t *testing.T) {
	tests := []struct {
		name        string
		development bool
	}{
		{
			name:        "should keep the status in development",
			development: true,
		},
		{
			name: "should leave the status out of a release",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadGateway)
			}))
			t.Cleanup(server.Close)
			var logs bytes.Buffer
			svc := NewOllamaService(OllamaOptions{
				Access: ollamaAt(t, server.URL),
				Logger: slog.New(slog.NewTextHandler(&logs, nil)),
				IsDevelopment: func() bool {
					return tt.development
				},
			})

			require.Error(t, svc.Connect(t.Context()))

			require.Contains(t, logs.String(), "ollama was not detected")
			require.Equal(t, tt.development, strings.Contains(logs.String(), "answered 502"))
		})
	}
}
