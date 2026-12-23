package desktop

import (
	"bytes"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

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
	require.NoFileExists(t, filepath.Join(dir, databaseFile+"-wal"))
}
