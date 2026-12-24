package settings

import (
	"context"
	"database/sql"
	"uuid"
)

const (
	hostIDKey = "host_id"
)

type (
	Store struct {
		db *sql.DB
	}
)

func New(db *sql.DB) Store {
	return Store{db: db}
}

func (s Store) EnsureHostID(ctx context.Context) (string, error) {
	_, err := s.db.ExecContext(
		ctx,
		`INSERT OR IGNORE INTO settings (key, value) VALUES (?, ?)`,
		hostIDKey,
		"urn:uuid:"+uuid.NewV4().String(),
	)
	if err != nil {
		return "", err
	}

	var id string
	err = s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, hostIDKey).Scan(&id)
	return id, err
}
