package desktop

import (
	"io"
	"log/slog"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

func TestNew_ShouldInstallEditMenuForClipboardAndUndo(t *testing.T) {
	app := New(Options{
		Assets: fstest.MapFS{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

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
