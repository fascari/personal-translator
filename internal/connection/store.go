package connection

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	selectColumns = `
	SELECT id, provider, external_id, billing_class, label, status, metadata, model, created_at, updated_at
	FROM connections`
)

type (
	scanner interface {
		Scan(dest ...any) error
	}

	Store struct {
		db  *sql.DB
		now func() time.Time
	}
)

func NewStore(db *sql.DB, now func() time.Time) Store {
	return Store{
		db:  db,
		now: now,
	}
}

// Save leaves the model alone, because a sign-in or a token refresh saves a connection without knowing it.
func (s Store) Save(ctx context.Context, c Connection) error {
	now := s.now().UTC().Unix()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO connections
			(id, provider, external_id, billing_class, label, status, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			provider      = excluded.provider,
			external_id   = excluded.external_id,
			billing_class = excluded.billing_class,
			label         = excluded.label,
			status        = excluded.status,
			metadata      = excluded.metadata,
			updated_at    = excluded.updated_at`,
		c.ID,
		c.Provider,
		c.ExternalID,
		c.BillingClass,
		c.Label,
		c.Status,
		string(c.Metadata),
		now,
		now,
	)
	return err
}

func (s Store) SaveModel(ctx context.Context, id string, model string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE connections SET model = ?, updated_at = ? WHERE id = ?`, model, s.now().UTC().Unix(), id)
	if err != nil {
		return fmt.Errorf("saving the model of connection %s: %w", id, err)
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("saving the model of connection %s: %w", id, err)
	}
	if updated == 0 {
		return fmt.Errorf("saving the model of connection %s: %w", id, ErrNotFound)
	}
	return nil
}

func (s Store) Fetch(ctx context.Context, id string) (Connection, error) {
	c, err := scan(s.db.QueryRowContext(ctx, selectColumns+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Connection{}, ErrNotFound
	}
	return c, err
}

func (s Store) FetchByProvider(ctx context.Context, provider Provider) (Connection, error) {
	c, err := scan(s.db.QueryRowContext(ctx, selectColumns+` WHERE provider = ? ORDER BY created_at, id LIMIT 1`, provider))
	if errors.Is(err, sql.ErrNoRows) {
		return Connection{}, fmt.Errorf("fetching the connection of %s: %w", provider, ErrNotFound)
	}
	return c, err
}

func (s Store) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM connections WHERE id = ?`, id)
	return err
}

func (s Store) List(ctx context.Context) (connections []Connection, err error) {
	rows, err := s.db.QueryContext(ctx, selectColumns+` ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
	}()

	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, err
		}
		connections = append(connections, c)
	}
	return connections, rows.Err()
}

func scan(row scanner) (Connection, error) {
	var (
		c         Connection
		metadata  string
		createdAt int64
		updatedAt int64
	)
	err := row.Scan(&c.ID, &c.Provider, &c.ExternalID, &c.BillingClass, &c.Label, &c.Status, &metadata, &c.Model, &createdAt, &updatedAt)
	if err != nil {
		return Connection{}, err
	}
	c.Metadata = json.RawMessage(metadata)
	c.CreatedAt = time.Unix(createdAt, 0).UTC()
	c.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return c, nil
}
