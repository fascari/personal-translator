package desktop

import (
	"bytes"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/openai"
)

func TestNew_ShouldInstallEditMenuForClipboardAndUndo(t *testing.T) {
	app, err := New(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)

	menu := app.Menu.GetApplicationMenu()
	require.NotNil(t, menu)

	tests := []struct {
		name  string
		label string
	}{
		{
			name:  "should offer Undo",
			label: "Undo",
		},
		{
			name:  "should offer Cut",
			label: "Cut",
		},
		{
			name:  "should offer Copy",
			label: "Copy",
		},
		{
			name:  "should offer Paste",
			label: "Paste",
		},
		{
			name:  "should offer Select All",
			label: "Select All",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.NotNil(t, menu.FindByLabel(tt.label))
		})
	}
}

func TestNewAppOptions_ShouldSendTranslationPiecesToTheWindow(t *testing.T) {
	opts := Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	}
	app, err := New(t.Context(), opts)
	require.NoError(t, err)
	opts.DataDir = t.TempDir()
	config, err := newAppOptions(t.Context(), opts)
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)
	svc, ok := config.Services[1].Instance().(*TranslationsService)
	require.True(t, ok)
	received := make(chan any, 1)
	t.Cleanup(app.Event.On("translation:delta", func(event *application.CustomEvent) {
		received <- event.Data
	}))
	delta := TranslationDeltaDTO{
		RequestID: requestID001,
		Provider:  "ChatGPT",
		Model:     "Model A",
		Text:      "RESULT",
	}

	svc.emit(delta)

	select {
	case got := <-received:
		require.Equal(t, delta, got)
	case <-time.After(5 * time.Second):
		require.Fail(t, "the window received nothing")
	}
	require.True(t, svc.isDevelopment())
}

func TestNewAppOptions_ShouldNeverGiveWailsADebugLog(t *testing.T) {
	var logs bytes.Buffer
	config, err := newAppOptions(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)
	t.Cleanup(config.OnShutdown)

	config.Logger.Debug("one", "args", sourceText)
	config.Logger.With("id", 1).WithGroup("call").Debug("two", "args", sourceText)
	config.Logger.With("id", 1).Info("three")

	require.NotContains(t, logs.String(), sourceText)
	require.Contains(t, logs.String(), "msg=three id=1")
}

func TestNewAppOptions_ShouldCloseSignInAndDatabaseOnShutdown(t *testing.T) {
	var logs bytes.Buffer
	dir := t.TempDir()
	config, err := newAppOptions(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.NewTextHandler(&logs, nil)),
		DataDir: dir,
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)
	svc, ok := config.Services[0].Instance().(*ConnectionsService)
	require.True(t, ok)
	require.FileExists(t, filepath.Join(dir, databaseFile+"-wal"))

	config.OnShutdown()
	_, signInErr := svc.ConnectChatGPT(t.Context())

	require.Error(t, signInErr)
	require.Contains(t, logs.String(), openai.ErrClosed.Error())
	logs.Reset()
	_, signOutErr := svc.SignOutChatGPT(t.Context(), "CONN001")
	require.Error(t, signOutErr)
	require.Contains(t, logs.String(), openai.ErrClosed.Error())
	require.NoFileExists(t, filepath.Join(dir, databaseFile+"-wal"))
}
