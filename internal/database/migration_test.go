package database

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrate_ShouldRollBackAFailedMigration(t *testing.T) {
	db, err := Open(t.Context(), filepath.Join(t.TempDir(), "app.db"))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})
	broken := migration{
		version: 2,
		sql:     "CREATE TABLE half_done (id TEXT); INSERT INTO missing_table VALUES (1);",
	}

	err = migrate(t.Context(), db, []migration{broken})

	require.ErrorIs(t, err, ErrMigration{})
	failed, ok := errors.AsType[ErrMigration](err)
	require.True(t, ok)
	require.Equal(t, 2, failed.Version)
	require.Equal(t, []string{"connections", "settings"}, tableNames(t, db))
	require.Equal(t, "1", pragma(t, db, "user_version"))
}
