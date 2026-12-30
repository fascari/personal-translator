package settings

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/database"
)

func openStore(t *testing.T) Store {
	t.Helper()

	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return New(db)
}

func TestStore_Preferences_ShouldKeepEachChoice(t *testing.T) {
	store := openStore(t)
	empty, err := store.Preferences(t.Context())
	require.NoError(t, err)
	require.Empty(t, empty)

	require.NoError(t, store.SaveDisplayName(t.Context(), "Bia"))
	require.NoError(t, store.SaveDisplayName(t.Context(), "Ana"))
	require.NoError(t, store.SaveOllamaAddress(t.Context(), "http://127.0.0.1:5000"))
	require.NoError(t, store.SaveActiveProvider(t.Context(), "ollama"))
	require.NoError(t, store.SaveHistoryChoice(t.Context(), HistoryOff))
	require.NoError(t, store.SaveHistoryRetention(t.Context(), "30_days"))
	require.NoError(t, store.SaveUpdateChecks(t.Context(), false))

	got, err := store.Preferences(t.Context())
	require.NoError(t, err)
	require.Equal(t, Preferences{
		DisplayName:    "Ana",
		OllamaAddress:  "http://127.0.0.1:5000",
		ActiveProvider: "ollama",

		History:          HistoryOff,
		HistoryRetention: "30_days",

		SkipsUpdateChecks: true,
	}, got)
}

func TestStore_SaveUpdateChecks_ShouldTurnThemOnAgain(t *testing.T) {
	store := openStore(t)
	require.NoError(t, store.SaveUpdateChecks(t.Context(), false))

	require.NoError(t, store.SaveUpdateChecks(t.Context(), true))
	got, err := store.Preferences(t.Context())

	require.NoError(t, err)
	require.Equal(t, Preferences{}, got)
}

func TestStore_SavesHistory_ShouldStayOffUntilTurnedOn(t *testing.T) {
	store := openStore(t)

	for _, step := range []struct {
		choice HistoryChoice
		want   bool
	}{
		{
			choice: "",
		},
		{
			choice: HistoryOn,
			want:   true,
		},
		{
			choice: HistoryOff,
		},
	} {
		require.NoError(t, store.SaveHistoryChoice(t.Context(), step.choice))

		got, err := store.SavesHistory(t.Context())

		require.NoError(t, err)
		require.Equal(t, step.want, got)
	}
}

func TestStore_ActivateIfNone_ShouldNotReplaceAChoice(t *testing.T) {
	store := openStore(t)

	require.NoError(t, store.ActivateIfNone(t.Context(), "ollama"))
	require.NoError(t, store.ActivateIfNone(t.Context(), "chatgpt"))

	got, err := store.Preferences(t.Context())
	require.NoError(t, err)
	require.Equal(t, Preferences{ActiveProvider: "ollama"}, got)
}

func TestStore_Deactivate_ShouldLeaveNoProviderUntilTheNextChoice(t *testing.T) {
	store := openStore(t)
	require.NoError(t, store.SaveActiveProvider(t.Context(), "ollama"))

	require.NoError(t, store.Deactivate(t.Context(), "chatgpt"))
	kept, err := store.Preferences(t.Context())
	require.NoError(t, err)
	require.NoError(t, store.Deactivate(t.Context(), "ollama"))
	cleared, err := store.Preferences(t.Context())
	require.NoError(t, err)
	require.NoError(t, store.ActivateIfNone(t.Context(), "chatgpt"))
	next, err := store.Preferences(t.Context())
	require.NoError(t, err)

	require.Equal(t, Preferences{ActiveProvider: "ollama"}, kept)
	require.Empty(t, cleared)
	require.Equal(t, Preferences{ActiveProvider: "chatgpt"}, next)
}

func TestStore_Preferences_ShouldFailWhenTheListIsCut(t *testing.T) {
	store := openStore(t)
	_, err := store.db.ExecContext(t.Context(), `
		DROP TABLE settings;
		CREATE TABLE amounts (key TEXT, amount INTEGER);
		INSERT INTO amounts VALUES ('display_name', 1), ('active_provider', -9223372036854775808);
		CREATE VIEW settings AS SELECT key, abs(amount) AS value FROM amounts`)
	require.NoError(t, err)

	_, err = store.Preferences(t.Context())

	require.ErrorContains(t, err, "integer overflow")
}
