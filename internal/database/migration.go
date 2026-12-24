package database

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	"github.com/pressly/goose/v3"
)

var (
	//go:embed migrations/*.sql
	migrationFiles embed.FS
)

func migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return err
	}
	// Not closed here, because Provider.Close would close db, which the caller keeps.
	//noinspection GoResourceLeak
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, files)
	if err != nil {
		return err
	}

	// Checked here, because goose accepts a database from a newer app version.
	current, latest, err := provider.GetVersions(ctx)
	if err != nil {
		return err
	}
	if current > latest {
		return ErrNewerSchema{
			Found: current,
			Known: latest,
		}
	}
	_, err = provider.Up(ctx)
	return err
}
