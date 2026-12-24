package settings

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/database"
)

var (
	uuidV4URN = regexp.MustCompile(`^urn:uuid:[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

func TestStore_EnsureHostID_ShouldGenerateOnceAndKeepItAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")

	first, err := database.Open(t.Context(), path)
	require.NoError(t, err)
	created, err := New(first).EnsureHostID(t.Context())
	require.NoError(t, err)
	again, err := New(first).EnsureHostID(t.Context())
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := database.Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, second.Close())
	})
	reopened, err := New(second).EnsureHostID(t.Context())
	require.NoError(t, err)

	require.Regexp(t, uuidV4URN, created)
	require.Equal(t, created, again)
	require.Equal(t, created, reopened)
}

func TestStore_EnsureHostID_ShouldDifferBetweenInstallations(t *testing.T) {
	var ids []string
	for range 2 {
		db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
		require.NoError(t, err)
		t.Cleanup(func() {
			require.NoError(t, db.Close())
		})

		id, err := New(db).EnsureHostID(t.Context())
		require.NoError(t, err)
		ids = append(ids, id)
	}

	require.NotEqual(t, ids[0], ids[1])
}
