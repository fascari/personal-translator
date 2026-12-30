package desktop

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/history"
	"github.com/fascari/personal-translator/internal/keychain/keychaintest"
	"github.com/fascari/personal-translator/internal/settings"
)

func TestNewAppOptions_ShouldDeleteExpiredHistoryEveryDayUntilShutdown(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		config, native, err := newAppOptions(context.WithoutCancel(t.Context()), Options{
			Assets:  fstest.MapFS{},
			Logger:  slog.New(slog.DiscardHandler),
			DataDir: dir,
			Secrets: keychaintest.NewMemory(),
		}, func() {})
		require.NoError(t, err)
		preferences := native.window.preferences
		require.NoError(t, preferences.SaveHistoryChoice(t.Context(), settings.HistoryOn))
		require.NoError(t, preferences.SaveHistoryRetention(t.Context(), "7_days"))
		svc, ok := config.Services[6].Instance().(*HistoryService)
		require.True(t, ok)
		save := func(source string) {
			_, err := svc.entries.SaveIfEnabled(t.Context(), history.Entry{Source: source})
			require.NoError(t, err)
		}
		list := func() []string {
			page, err := svc.List(t.Context(), HistoryQueryDTO{})
			require.NoError(t, err)
			var sources []string
			for _, e := range page.Entries {
				sources = append(sources, e.Source)
			}
			return sources
		}

		save("first")
		<-time.After(3 * 24 * time.Hour)
		save("second")
		<-time.After(3*24*time.Hour + 23*time.Hour)
		synctest.Wait()
		before := list()
		<-time.After(26 * time.Hour)
		synctest.Wait()
		after := list()
		config.OnShutdown()

		require.Equal(t, []string{"second", "first"}, before)
		require.Equal(t, []string{"second"}, after)
	})
}

func TestHistoryCleanup_ShouldLogWhatItCouldNotDo(t *testing.T) {
	tests := []struct {
		name    string
		broken  string
		wantLog string
	}{
		{
			name:    "should say that the entries were not deleted",
			broken:  `DROP TABLE history_entries`,
			wantLog: "delete expired history",
		},
		{
			name:    "should say that the retention was not read",
			broken:  `DROP TABLE settings`,
			wantLog: "read the history retention",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openDatabase(t)
			preferences := settings.New(db)
			require.NoError(t, preferences.SaveHistoryRetention(t.Context(), "7_days"))
			_, err := db.ExecContext(t.Context(), tt.broken)
			require.NoError(t, err)
			var logs bytes.Buffer

			startHistoryCleanup(t.Context(), historyCleanupOptions{
				Entries:     history.NewStore(db, time.Now, preferences),
				Preferences: preferences,
				Now:         time.Now,
				Logger:      slog.New(slog.NewTextHandler(&logs, nil)),
			}).close()

			require.Contains(t, logs.String(), tt.wantLog)
		})
	}
}
