package history

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/database"
)

const (
	secretWord = "zebrasecreta"
)

var (
	errPreferences = errors.New("the settings are locked")
)

type (
	fakePreferences struct {
		isOn   bool
		err    error
		onRead func()
	}

	storeHarness struct {
		store       Store
		db          *sql.DB
		path        string
		preferences *fakePreferences
		now         time.Time
	}
)

func (f *fakePreferences) SavesHistory(context.Context) (bool, error) {
	isOn, err := f.isOn, f.err
	if f.onRead != nil {
		f.onRead()
	}
	return isOn, err
}

func openStore(t *testing.T) *storeHarness {
	t.Helper()

	h := &storeHarness{
		path:        filepath.Join(t.TempDir(), "app.db"),
		preferences: &fakePreferences{isOn: true},
		now:         time.Date(2026, time.December, 29, 12, 0, 0, 0, time.UTC),
	}
	db, err := database.Open(t.Context(), h.path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	h.db = db
	h.store = NewStore(db, func() time.Time {
		return h.now
	}, h.preferences)
	return h
}

func (h *storeHarness) save(t *testing.T, e Entry) Entry {
	t.Helper()

	id, err := h.store.SaveIfEnabled(t.Context(), e)
	require.NoError(t, err)
	e.ID = id
	e.CreatedAt = h.now
	return e
}

func (h *storeHarness) list(t *testing.T, search string) []Entry {
	t.Helper()

	page, err := h.store.List(t.Context(), Query{Search: search})
	require.NoError(t, err)
	require.False(t, page.HasMore)
	return page.Entries
}

func translatedEntry(source string) Entry {
	return Entry{
		Operation:      "translate",
		SourceLanguage: "pt-BR",
		TargetLanguage: "en-US",
		Tone:           "casual",
		Profile:        "Ana's voice",
		Provider:       "ChatGPT",
		Model:          "Model A",
		Source:         source,
		Result:         "RESULT",
	}
}

func TestStore_SaveIfEnabled_ShouldStoreTheWholeEntry(t *testing.T) {
	h := openStore(t)

	saved := h.save(t, translatedEntry("oi"))

	require.Equal(t, []Entry{saved}, h.list(t, ""))
}

func TestStore_SaveIfEnabled_ShouldStoreNothingWhenOff(t *testing.T) {
	h := openStore(t)
	h.preferences.isOn = false

	id, err := h.store.SaveIfEnabled(t.Context(), translatedEntry("oi"))

	require.NoError(t, err)
	require.Zero(t, id)
	require.Empty(t, h.list(t, ""))
}

func TestStore_SaveIfEnabled_ShouldStoreNothingWhenTurnedOffMeanwhile(t *testing.T) {
	h := openStore(t)
	h.preferences.onRead = func() {
		h.preferences.isOn = false
	}

	id, err := h.store.SaveIfEnabled(t.Context(), translatedEntry(secretWord))

	require.NoError(t, err)
	require.Zero(t, id)
	require.Empty(t, h.list(t, ""))
	require.Empty(t, h.list(t, secretWord))
	require.False(t, h.hasSecretOnDisk(t))
}

func TestStore_SaveIfEnabled_ShouldStoreNothingWhenTheSettingIsUnreadable(t *testing.T) {
	h := openStore(t)
	h.preferences.err = errPreferences

	_, err := h.store.SaveIfEnabled(t.Context(), translatedEntry("oi"))

	require.ErrorIs(t, err, errPreferences)
	require.Empty(t, h.list(t, ""))
}

func TestStore_SaveIfEnabled_ShouldReplaceAnEntryAndItsRating(t *testing.T) {
	h := openStore(t)
	other := h.save(t, translatedEntry("um"))
	old := translatedEntry("dois")
	old.Result = secretWord
	old = h.save(t, old)
	require.NoError(t, h.store.Rate(t.Context(), old.ID, Liked))
	refined := old
	refined.Tone = "formal"
	refined.Profile = "Neutral"
	refined.Provider = "Ollama"
	refined.Model = "Model B"
	refined.Result = "shorter"
	refined.Rating = Liked

	id, err := h.store.SaveIfEnabled(t.Context(), refined)

	refined.Rating = Unrated
	require.NoError(t, err)
	require.Equal(t, old.ID, id)
	require.Equal(t, []Entry{refined, other}, h.list(t, ""))
	require.Equal(t, []Entry{refined}, h.list(t, "shorter"))
	require.Empty(t, h.list(t, secretWord))
	require.False(t, h.hasSecretOnDisk(t))
}

func TestStore_SaveIfEnabled_ShouldAddAnEntryInPlaceOfOneThatIsGone(t *testing.T) {
	h := openStore(t)
	gone := h.save(t, translatedEntry("oi"))
	require.NoError(t, h.store.Delete(t.Context(), gone.ID))

	id, err := h.store.SaveIfEnabled(t.Context(), gone)

	require.NoError(t, err)
	require.NotEqual(t, gone.ID, id)
	gone.ID = id
	require.Equal(t, []Entry{gone}, h.list(t, ""))
}

func TestStore_SaveIfEnabled_ShouldReplaceNothingWhenTurnedOff(t *testing.T) {
	h := openStore(t)
	saved := h.save(t, translatedEntry("oi"))
	refined := saved
	refined.Result = "shorter"

	h.preferences.onRead = func() {
		h.preferences.isOn = false
	}
	for range 2 {
		id, err := h.store.SaveIfEnabled(t.Context(), refined)

		require.NoError(t, err)
		require.Zero(t, id)
		require.Equal(t, []Entry{saved}, h.list(t, ""))
	}
}

func TestStore_SaveIfEnabled_ShouldStoreNothingWhenTheSecondReadFails(t *testing.T) {
	h := openStore(t)
	h.preferences.onRead = func() {
		h.preferences.err = errPreferences
	}

	_, err := h.store.SaveIfEnabled(t.Context(), translatedEntry("oi"))

	require.ErrorIs(t, err, errPreferences)
	require.Empty(t, h.list(t, ""))
}

func TestStore_SaveIfEnabled_ShouldWaitForAnotherWrite(t *testing.T) {
	h := openStore(t)
	other, err := h.db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	_, err = other.ExecContext(t.Context(), `INSERT INTO settings (key, value) VALUES ('k', 'v')`)
	require.NoError(t, err)

	saved := make(chan error, 1)
	go func() {
		_, err := h.store.SaveIfEnabled(t.Context(), Entry{Source: "oi"})
		saved <- err
	}()
	select {
	case err := <-saved:
		require.NoError(t, errors.Join(err, other.Rollback()))
		require.Fail(t, "saved during the write of another connection")
	case <-time.After(100 * time.Millisecond):
	}
	require.NoError(t, other.Commit())

	require.NoError(t, <-saved)
	page, err := h.store.List(t.Context(), Query{})
	require.NoError(t, err)
	want := Entry{
		ID:        1,
		CreatedAt: h.now,
		Source:    "oi",
	}
	require.Equal(t, []Entry{want}, page.Entries)
}

func TestStore_List_ShouldSearchTheTexts(t *testing.T) {
	h := openStore(t)
	draft := translatedEntry("A reunião caiu")
	draft.Result = "The meeting is off"
	meeting := h.save(t, draft)
	review := h.save(t, translatedEntry("Vou revisar o PR"))
	quoted := h.save(t, translatedEntry(`disse "a-b" OR nada`))

	tests := []struct {
		name   string
		search string
		want   []Entry
	}{
		{
			name:   "should find a word without its accents",
			search: "REUNIAO",
			want:   []Entry{meeting},
		},
		{
			name:   "should find the start of a word",
			search: "reun",
			want:   []Entry{meeting},
		},
		{
			name:   "should find every word across both texts",
			search: "meeting caiu",
			want:   []Entry{meeting},
		},
		{
			name:   "should need every word",
			search: "reunião revisar",
		},
		{
			name:   "should take search operators as text",
			search: `"a-b" OR`,
			want:   []Entry{quoted},
		},
		{
			name:   "should find nothing for punctuation alone",
			search: `"`,
		},
		{
			name:   "should list everything, newest first, for a blank search",
			search: "  ",
			want:   []Entry{quoted, review, meeting},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, h.list(t, tt.search))
		})
	}
}

func TestStore_List_ShouldFindTheNewTextOfAnEntry(t *testing.T) {
	h := openStore(t)
	changed := h.save(t, translatedEntry("oi"))
	changed.Result = "changed"

	_, err := h.db.ExecContext(t.Context(), `UPDATE history_entries SET result = 'changed'`)

	require.NoError(t, err)
	require.Equal(t, []Entry{changed}, h.list(t, "changed"))
	require.Empty(t, h.list(t, "RESULT"))
}

func TestStore_List_ShouldContinueWhereThePageEnded(t *testing.T) {
	h := openStore(t)
	var newestFirst []Entry
	for i := range pageSize + 1 {
		newestFirst = append(newestFirst, h.save(t, translatedEntry(fmt.Sprintf("texto %d", i))))
	}
	slices.Reverse(newestFirst)

	for _, search := range []string{"", "texto"} {
		first, err := h.store.List(t.Context(), Query{Search: search})
		require.NoError(t, err)
		require.Equal(t, Page{
			Entries: newestFirst[:pageSize],
			HasMore: true,
		}, first)

		second, err := h.store.List(t.Context(), Query{
			Search: search,
			Before: newestFirst[pageSize-1].ID,
		})
		require.NoError(t, err)
		require.Equal(t, Page{Entries: newestFirst[pageSize:]}, second)
	}
}

func TestStore_Rate_ShouldChangeOnlyItsEntry(t *testing.T) {
	h := openStore(t)
	other := h.save(t, translatedEntry("um"))
	rated := h.save(t, translatedEntry("dois"))

	for _, rating := range []Rating{Liked, Disliked, Unrated} {
		require.NoError(t, h.store.Rate(t.Context(), rated.ID, rating))

		rated.Rating = rating
		require.Equal(t, []Entry{rated, other}, h.list(t, ""))
	}
}

func TestStore_Rate_ShouldChangeNothingWhenRefused(t *testing.T) {
	h := openStore(t)
	saved := h.save(t, translatedEntry("oi"))
	require.NoError(t, h.store.Rate(t.Context(), saved.ID, Liked))
	saved.Rating = Liked

	unknownErr := h.store.Rate(t.Context(), saved.ID, "adored")
	goneErr := h.store.Rate(t.Context(), saved.ID+1, Disliked)

	require.ErrorIs(t, unknownErr, ErrUnknownRating)
	require.ErrorIs(t, goneErr, ErrNotFound)
	require.Equal(t, []Entry{saved}, h.list(t, ""))
}

func TestStore_Delete_ShouldRemoveOnlyItsEntry(t *testing.T) {
	h := openStore(t)
	first := h.save(t, translatedEntry("um"))
	second := h.save(t, translatedEntry("dois"))

	require.NoError(t, h.store.Delete(t.Context(), first.ID))

	require.Equal(t, []Entry{second}, h.list(t, ""))
	require.Empty(t, h.list(t, "um"))
	require.ErrorIs(t, h.store.Delete(t.Context(), first.ID), ErrNotFound)
}

func TestStore_Delete_ShouldNeverGiveItsIDToAnotherEntry(t *testing.T) {
	h := openStore(t)
	first := h.save(t, translatedEntry("um"))
	require.NoError(t, h.store.Delete(t.Context(), first.ID))

	second := h.save(t, translatedEntry("dois"))

	require.ErrorIs(t, h.store.Delete(t.Context(), first.ID), ErrNotFound)
	require.Equal(t, []Entry{second}, h.list(t, ""))
}

func TestStore_ShouldLeaveNoDeletedTextOnDisk(t *testing.T) {
	tests := []struct {
		name   string
		remove func(h *storeHarness, ctx context.Context) error
	}{
		{
			name: "should erase one deleted entry",
			remove: func(h *storeHarness, ctx context.Context) error {
				return h.store.Delete(ctx, 1)
			},
		},
		{
			name: "should erase everything when cleared",
			remove: func(h *storeHarness, ctx context.Context) error {
				return h.store.Clear(ctx)
			},
		},
		{
			name: "should erase what expired",
			remove: func(h *storeHarness, ctx context.Context) error {
				h.now = h.now.AddDate(1, 0, 0)
				return h.store.DeleteExpired(ctx, SevenDays)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openStore(t)
			h.save(t, translatedEntry("a "+secretWord+" caiu"))
			require.True(t, h.hasSecretOnDisk(t))

			require.NoError(t, tt.remove(h, t.Context()))

			require.False(t, h.hasSecretOnDisk(t))
			require.Empty(t, h.list(t, ""))
			require.Empty(t, h.list(t, secretWord))
		})
	}
}

func (h *storeHarness) hasSecretOnDisk(t *testing.T) bool {
	t.Helper()

	for _, suffix := range []string{"", "-wal"} {
		content, err := os.ReadFile(h.path + suffix)
		require.NoError(t, err)
		if bytes.Contains(content, []byte(secretWord)) {
			return true
		}
	}
	return false
}

func TestStore_DeleteExpired_ShouldFollowTheRetention(t *testing.T) {
	tests := []struct {
		name      string
		retention Retention
		wantAges  []int
	}{
		{
			name:      "should keep everything forever",
			retention: Forever,
			wantAges:  []int{0, 7, 8, 31, 91},
		},
		{
			name:     "should keep everything when nothing was chosen",
			wantAges: []int{0, 7, 8, 31, 91},
		},
		{
			name:      "should keep 90 days",
			retention: NinetyDays,
			wantAges:  []int{0, 7, 8, 31},
		},
		{
			name:      "should keep 30 days",
			retention: ThirtyDays,
			wantAges:  []int{0, 7, 8},
		},
		{
			name:      "should keep 7 days",
			retention: SevenDays,
			wantAges:  []int{0, 7},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := openStore(t)
			today := h.now
			byAge := map[int]Entry{}
			for _, age := range []int{91, 31, 8, 7, 0} {
				h.now = today.AddDate(0, 0, -age)
				byAge[age] = h.save(t, translatedEntry("oi"))
			}

			require.NoError(t, h.store.DeleteExpired(t.Context(), tt.retention))

			var want []Entry
			for _, age := range tt.wantAges {
				want = append(want, byAge[age])
			}
			require.Equal(t, want, h.list(t, ""))
		})
	}
}

func TestStore_DeleteExpired_ShouldDeleteNothingForAnUnknownRetention(t *testing.T) {
	h := openStore(t)
	saved := h.save(t, translatedEntry("oi"))
	h.now = h.now.AddDate(1, 0, 0)

	err := h.store.DeleteExpired(t.Context(), "2_days")

	require.ErrorIs(t, err, ErrUnknownRetention)
	require.Equal(t, []Entry{saved}, h.list(t, ""))
}

func TestStore_ShouldKeepItsLabelsAfterTheConnectionIsRemoved(t *testing.T) {
	h := openStore(t)
	_, err := h.db.ExecContext(t.Context(), `
		INSERT INTO connections (id, provider, external_id, billing_class, label, status, created_at, updated_at)
		VALUES ('CONN001', 'chatgpt', 'user_001', 'subscription', 'ana@example.com', 'connected', 1, 1)`)
	require.NoError(t, err)
	saved := h.save(t, translatedEntry("oi"))

	_, err = h.db.ExecContext(t.Context(), `DELETE FROM connections`)
	require.NoError(t, err)

	require.Equal(t, []Entry{saved}, h.list(t, ""))
}
