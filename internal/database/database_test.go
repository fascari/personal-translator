package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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

func settingValues(t *testing.T, db *sql.DB, key string) []string {
	t.Helper()

	rows, err := db.QueryContext(t.Context(), `SELECT value FROM settings WHERE key = ?`, key)
	require.NoError(t, err)
	defer func() {
		require.NoError(t, rows.Close())
	}()

	var values []string
	for rows.Next() {
		var value string
		require.NoError(t, rows.Scan(&value))
		values = append(values, value)
	}
	require.NoError(t, rows.Err())
	return values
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

	require.Equal(t, []string{
		"connections",
		"goose_db_version",
		"history_entries",
		"history_search",
		"history_search_config",
		"history_search_data",
		"history_search_docsize",
		"history_search_idx",
		"profiles",
		"settings",
	}, tableNames(t, db))
	require.Equal(t, 6, schemaVersion(t, db))
	require.Equal(t, "wal", pragma(t, db, "journal_mode"))
	require.Equal(t, "1", pragma(t, db, "secure_delete"))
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
				ALTER TABLE connections DROP COLUMN model; DROP TABLE profiles; DROP TABLE history_search; DROP TABLE history_entries; DROP TABLE goose_db_version;
				PRAGMA user_version = 1;
			`,
		},
		{
			name: "should keep it when the database is from before profiles",
			prepare: `
				INSERT INTO settings (key, value) VALUES ('host_id', 'urn:uuid:keep');
				DROP TABLE profiles; DROP TABLE history_search; DROP TABLE history_entries;
				DELETE FROM goose_db_version WHERE version_id > 3;
			`,
		},
		{
			name: "should keep it when the database is from before history",
			prepare: `
				INSERT INTO settings (key, value) VALUES ('host_id', 'urn:uuid:keep');
				DROP TABLE history_search; DROP TABLE history_entries;
				DELETE FROM goose_db_version WHERE version_id > 4;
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
			require.Subset(t, tableNames(t, second), []string{"profiles", "history_entries", "history_search"})
			require.Equal(t, 6, schemaVersion(t, second))
		})
	}
}

func TestOpen_ShouldKeepTheHistoryFromBeforeRatings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	first, err := Open(t.Context(), path)
	require.NoError(t, err)
	_, err = first.ExecContext(t.Context(), `
		ALTER TABLE history_entries DROP COLUMN rating;
		DELETE FROM goose_db_version WHERE version_id > 5;
		INSERT INTO history_entries
			(created_at, operation, source_language, target_language, tone, profile, provider, model, source, result)
		VALUES (1, 'translate', 'pt-BR', 'en-US', 'casual', 'Ana', 'ChatGPT', 'Model A', 'oi', 'hey');
	`)
	require.NoError(t, err)
	require.NoError(t, first.Close())

	second, err := Open(t.Context(), path)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, second.Close())
	})

	var row string
	err = second.QueryRowContext(t.Context(), `
		SELECT json_array(id, created_at, operation, source_language, target_language, tone, profile, provider, model, source, result, rating)
		FROM history_entries`).Scan(&row)
	require.NoError(t, err)
	require.JSONEq(t, `[1,1,"translate","pt-BR","en-US","casual","Ana","ChatGPT","Model A","oi","hey",""]`, row)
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
		Known: 6,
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

func TestOpen_ShouldKeepASignedInAccountActiveAfterTheUpdate(t *testing.T) {
	const account = `INSERT INTO connections
		(id, provider, external_id, billing_class, label, status, metadata, created_at, updated_at)
		VALUES ('CONN001', 'chatgpt', 'oaiapp_001|user_001', 'subscription', 'ana@example.com', '%s', '%s', 1, 1);`

	tests := []struct {
		name    string
		prepare string
		want    []string
	}{
		{
			name:    "should activate a connected account",
			prepare: fmt.Sprintf(account, "connected", `{"client_id":"oaiapp_001"}`),
			want:    []string{"chatgpt"},
		},
		{
			name:    "should activate an account whose session ended",
			prepare: fmt.Sprintf(account, "needs_sign_in", `{"client_id":"oaiapp_001"}`),
			want:    []string{"chatgpt"},
		},
		{
			name:    "should not activate an account that signed out",
			prepare: fmt.Sprintf(account, "needs_sign_in", `{"client_id":"oaiapp_001","signed_out":true}`),
		},
		{
			name: "should not activate anything on a new installation",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app.db")
			first, err := Open(t.Context(), path)
			require.NoError(t, err)
			_, err = first.ExecContext(t.Context(), `ALTER TABLE connections DROP COLUMN model; DROP TABLE profiles; DROP TABLE history_search; DROP TABLE history_entries; DELETE FROM goose_db_version WHERE version_id > 1; DELETE FROM settings;`+tt.prepare)
			require.NoError(t, err)
			require.NoError(t, first.Close())

			second, err := Open(t.Context(), path)
			require.NoError(t, err)
			t.Cleanup(func() {
				require.NoError(t, second.Close())
			})

			require.Equal(t, tt.want, settingValues(t, second, "active_provider"))
		})
	}
}
