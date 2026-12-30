package desktop

import (
	"log/slog"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
)

func TestNewMenuBarMenu_ShouldOfferOnlyWhatTheBuildCanDo(t *testing.T) {
	_, err := New(t.Context(), Options{
		Assets:  fstest.MapFS{},
		Logger:  slog.New(slog.DiscardHandler),
		DataDir: t.TempDir(),
		Secrets: keychaintest.NewMemory(),
	})
	require.NoError(t, err)

	tests := []struct {
		name            string
		version         string
		checkForUpdates func()
		want            []string
	}{
		{
			name:            "should show the version and the update check in a release",
			version:         runningVersion,
			checkForUpdates: func() {},
			want: []string{
				"Personal Translator 0.1.0",
				"",
				"Open",
				"Settings…",
				"Check for Updates…",
				"",
				"Quit Personal Translator",
			},
		},
		{
			name: "should show neither in a build without a version",
			want: []string{
				"Personal Translator",
				"",
				"Open",
				"Settings…",
				"",
				"Quit Personal Translator",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			menu := newMenuBarMenu(tt.version, menuActions{checkForUpdates: tt.checkForUpdates})

			var got []string
			for i := 0; menu.ItemAt(i) != nil; i++ {
				got = append(got, menu.ItemAt(i).Label())
			}
			require.Equal(t, tt.want, got)
			require.False(t, menu.ItemAt(0).Enabled())
		})
	}
}
