package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func tableNames(t *testing.T, db *sql.DB) []string {
	t.Helper()

	rows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, rows.Close())
	}()

	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	return names
}

func schemaVersion(t *testing.T, db *sql.DB) int {
	t.Helper()

	var version int
	err := db.QueryRowContext(t.Context(), `SELECT max(version_id) FROM goose_db_version`).Scan(&version)
	require.NoError(t, err)
	return version
}

func pragma(t *testing.T, db *sql.DB, name string) string {
	t.Helper()

	var value string
	err := db.QueryRowContext(t.Context(), "PRAGMA "+name).Scan(&value)
	require.NoError(t, err)
	return value
}

func TestOpen_ShouldMigrateEmptyDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "PersonalTranslator", "app.db")

	db, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	require.Equal(t, []string{"connections", "goose_db_version", "settings"}, tableNames(t, db))
	require.Equal(t, 1, schemaVersion(t, db))
	require.Equal(t, "wal", pragma(t, db, "journal_mode"))
}

func TestOpen_ShouldRestrictFileToItsOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "PersonalTranslator", "app.db")

	db, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, db.Close())
	})

	_, err = db.ExecContext(t.Context(), `INSERT INTO settings (key, value) VALUES ('k', 'v')`)
	require.NoError(t, err)

	tests := []struct {
		name string
		path string
		want os.FileMode
	}{
		{
			name: "should restrict the database file",
			path: path,
			want: 0o600,
		},
		{
			name: "should restrict the write-ahead log",
			path: path + "-wal",
			want: 0o600,
		},
		{
			name: "should restrict the folder",
			path: filepath.Dir(path),
			want: 0o700,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info, err := os.Stat(tt.path)
			require.NoError(t, err)
			require.Equal(t, tt.want, info.Mode().Perm())
		})
	}
}

func TestOpen_ShouldKeepDataWhenReopened(t *testing.T) {
	tests := []struct {
		name    string
		prepare string
	}{
		{
			name:    "should keep it when goose already ran",
			prepare: `INSERT INTO settings (key, value) VALUES ('host_id', 'urn:uuid:keep')`,
		},
		{
			name: "should keep it when the database is from before goose",
			prepare: `
				INSERT INTO settings (key, value) VALUES ('host_id', 'urn:uuid:keep');
				DROP TABLE goose_db_version;
				PRAGMA user_version = 1;
			`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			first, err := Open(t.Context(), path)
			require.NoError(t, err)
			_, err = first.ExecContext(t.Context(), tt.prepare)
			require.NoError(t, err)
			require.NoError(t, first.Close())

			second, err := Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, second.Close())
			})

			var value string
			err = second.QueryRowContext(t.Context(), `SELECT value FROM settings WHERE key = 'host_id'`).Scan(&value)
			require.NoError(t, err)
			require.Equal(t, "urn:uuid:keep", value)
			require.Equal(t, 1, schemaVersion(t, second))
		})
	}
}

func TestOpen_ShouldRefuseDatabaseFromNewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")

	first, err := Open(t.Context(), path)
	require.NoError(t, err)
	_, err = first.ExecContext(t.Context(), `INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, 1)`)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	_, err = Open(t.Context(), path)

	newer, ok := errors.AsType[ErrNewerSchema](err)
	require.True(t, ok)
	require.Equal(t, ErrNewerSchema{
		Found: 99,
		Known: 1,
	}, newer)
}

func TestOpen_ShouldRestrictFilesThatOthersCouldRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	first, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, first.Close())
	})
	files := []string{path, path + "-wal", path + "-shm"}
	for _, file := range files {
		require.NoError(t, os.Chmod(file, 0o644))
	}

	second, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, second.Close())
	})

	for _, file := range files {
		info, err := os.Stat(file)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm(), file)
	}
}

func TestOpen_ShouldStopWaitingForTheLockWithItsContext(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockDir(t.Context(), dir)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, unlock())
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	t.Cleanup(cancel)

	_, err = Open(ctx, filepath.Join(dir, "app.db"))

	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestOpen_ShouldMigrateOnceWhenOpenedTogether(t *testing.T) {
	const (
		rounds  = 20
		openers = 4
	)

	for range rounds {
		path := filepath.Join(t.TempDir(), "app.db")
		errs := make([]error, openers)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				db, err := Open(t.Context(), path)
				if err == nil {
					err = db.Close()
				}
				errs[i] = err
			})
		}
		wg.Wait()

		require.NoError(t, errors.Join(errs...))
	}
}
