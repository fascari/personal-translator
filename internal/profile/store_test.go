package profile

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/database"
)

func openStore(t *testing.T) (Store, *sql.DB) {
	t.Helper()

	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	return NewStore(db, func() time.Time {
		return time.Unix(1, 0)
	}), db
}

func TestStore_Create_ShouldStoreTheWholeProfile(t *testing.T) {
	store, _ := openStore(t)

	created, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	fetched, err := store.Fetch(t.Context(), created.ID)
	require.NoError(t, err)

	want := VoiceProfile()
	want.ID = created.ID
	require.NotEmpty(t, created.ID)
	require.Equal(t, want, created)
	require.Equal(t, want, fetched)
}

func TestStore_Create_ShouldNeverReplaceAnotherProfile(t *testing.T) {
	store, _ := openStore(t)
	builtIn, err := store.Fetch(t.Context(), NeutralID)
	require.NoError(t, err)

	first, err := store.Create(t.Context(), builtIn)
	require.NoError(t, err)
	second, err := store.Create(t.Context(), first)
	require.NoError(t, err)
	listed, err := store.List(t.Context())
	require.NoError(t, err)

	require.False(t, first.IsBuiltIn)
	require.Equal(t, "Neutral 2", first.Name)
	require.Equal(t, "Neutral 3", second.Name)
	require.NotEqual(t, first.ID, second.ID)
	require.Equal(t, []Profile{first, second}, listed[2:])
}

func TestStore_Save_ShouldChangeOnlyItsProfile(t *testing.T) {
	store, _ := openStore(t)
	edited, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	other, err := store.Create(t.Context(), Profile{Name: "Zoe"})
	require.NoError(t, err)

	edited.Name = "Bia"
	edited.Examples = nil
	edited.LocalOnly = false
	require.NoError(t, store.Save(t.Context(), edited))
	listed, err := store.List(t.Context())
	require.NoError(t, err)

	require.Equal(t, []Profile{edited, other}, listed[2:])
}

func TestStore_Save_ShouldKeepTheStoredProfileWhenRefused(t *testing.T) {
	store, _ := openStore(t)
	saved, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	invalid := saved
	invalid.Name = " "

	err = store.Save(t.Context(), invalid)

	require.ErrorIs(t, err, ErrInvalid{Reason: "it needs a name"})
	fetched, err := store.Fetch(t.Context(), saved.ID)
	require.NoError(t, err)
	require.Equal(t, saved, fetched)
}

func TestStore_ShouldKeepBuiltInProfilesReadOnly(t *testing.T) {
	store, _ := openStore(t)
	neutral, err := store.Fetch(t.Context(), NeutralID)
	require.NoError(t, err)
	devChat, err := store.Fetch(t.Context(), DevChatID)
	require.NoError(t, err)

	for _, p := range []Profile{neutral, devChat} {
		changed := p
		changed.Name = "Changed"
		require.True(t, p.IsBuiltIn)
		require.ErrorIs(t, store.Save(t.Context(), changed), ErrReadOnly)
		require.ErrorIs(t, store.Delete(t.Context(), p.ID), ErrReadOnly)
	}

	listed, err := store.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, "Neutral", neutral.Name)
	require.Equal(t, "Dev chat", devChat.Name)
	require.Equal(t, []Profile{neutral, devChat}, listed)
}

func TestStore_ShouldReportAProfileThatIsGone(t *testing.T) {
	store, _ := openStore(t)
	gone, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	require.NoError(t, store.Delete(t.Context(), gone.ID))

	_, fetchErr := store.Fetch(t.Context(), gone.ID)

	require.ErrorIs(t, fetchErr, ErrNotFound)
	require.ErrorIs(t, store.Save(t.Context(), gone), ErrNotFound)
	require.ErrorIs(t, store.Delete(t.Context(), gone.ID), ErrNotFound)
}

func TestStore_Fetch_ShouldNotCallACorruptProfileMissing(t *testing.T) {
	store, db := openStore(t)
	saved, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), `UPDATE profiles SET document = '{'`)
	require.NoError(t, err)

	_, err = store.Fetch(t.Context(), saved.ID)

	require.ErrorIs(t, err, ErrUnreadable)
	require.NotErrorIs(t, err, ErrNotFound)
}

func TestStore_List_ShouldSortNamesWithoutTheirCase(t *testing.T) {
	store, _ := openStore(t)
	bia, err := store.Create(t.Context(), Profile{Name: "bia"})
	require.NoError(t, err)
	zoe, err := store.Create(t.Context(), Profile{Name: "Zoe"})
	require.NoError(t, err)
	ana, err := store.Create(t.Context(), Profile{Name: "Ana"})
	require.NoError(t, err)

	listed, err := store.List(t.Context())

	require.NoError(t, err)
	require.Equal(t, []Profile{ana, bia, zoe}, listed[2:])
}

func TestStore_Save_ShouldKeepWhenTheProfileWasCreated(t *testing.T) {
	store, db := openStore(t)
	saved, err := store.Create(t.Context(), VoiceProfile())
	require.NoError(t, err)
	store.now = func() time.Time {
		return time.Unix(2, 0)
	}

	require.NoError(t, store.Save(t.Context(), saved))

	var createdAt, updatedAt int64
	err = db.QueryRowContext(t.Context(), `SELECT created_at, updated_at FROM profiles`).Scan(&createdAt, &updatedAt)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, []int64{createdAt, updatedAt})
}
