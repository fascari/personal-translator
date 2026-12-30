package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"
)

const (
	hostIDKey      = "host_id"
	fallbacksKey   = "fallbacks"
	windowFrameKey = "window_frame"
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

func (s Store) Preferences(ctx context.Context) (preferences Preferences, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return Preferences{}, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
	}()

	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return Preferences{}, err
		}
		values[key] = value
	}
	return Preferences{
		DisplayName:    values[displayNameKey],
		OllamaAddress:  values[ollamaAddressKey],
		ActiveProvider: values[activeProviderKey],
		ActiveProfile:  values[activeProfileKey],

		History:          HistoryChoice(values[historyKey]),
		HistoryRetention: values[retentionKey],

		SkipsUpdateChecks: values[updateChecksKey] == updateChecksOff,
	}, rows.Err()
}

func (s Store) SaveDisplayName(ctx context.Context, name string) error {
	return s.save(ctx, displayNameKey, name)
}

func (s Store) SaveOllamaAddress(ctx context.Context, address string) error {
	return s.save(ctx, ollamaAddressKey, address)
}

func (s Store) SaveActiveProvider(ctx context.Context, provider string) error {
	return s.save(ctx, activeProviderKey, provider)
}

func (s Store) SaveActiveProfile(ctx context.Context, profile string) error {
	return s.save(ctx, activeProfileKey, profile)
}

func (s Store) SaveHistoryChoice(ctx context.Context, choice HistoryChoice) error {
	return s.save(ctx, historyKey, string(choice))
}

func (s Store) SaveHistoryRetention(ctx context.Context, retention string) error {
	return s.save(ctx, retentionKey, retention)
}

func (s Store) SaveUpdateChecks(ctx context.Context, isOn bool) error {
	choice := updateChecksOff
	if isOn {
		choice = updateChecksOn
	}
	return s.save(ctx, updateChecksKey, choice)
}

func (s Store) SavesHistory(ctx context.Context) (bool, error) {
	preferences, err := s.Preferences(ctx)
	if err != nil {
		return false, err
	}
	return preferences.History == HistoryOn, nil
}

func (s Store) ActivateIfNone(ctx context.Context, provider string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value WHERE value = ''`,
		activeProviderKey,
		provider,
	)
	return err
}

func (s Store) Deactivate(ctx context.Context, provider string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE settings SET value = '' WHERE key = ? AND value = ?`, activeProviderKey, provider)
	return err
}

func (s Store) Fallbacks(ctx context.Context) ([]Fallback, error) {
	var saved []Fallback
	if err := s.readDocument(ctx, fallbacksKey, &saved); err != nil && !errors.Is(err, ErrNotSaved) {
		return nil, err
	}
	return saved, nil
}

func (s Store) SaveFallbacks(ctx context.Context, fallbacks []Fallback) error {
	return s.saveDocument(ctx, fallbacksKey, fallbacks)
}

func (s Store) WindowFrame(ctx context.Context) (WindowFrame, error) {
	var frame WindowFrame
	err := s.readDocument(ctx, windowFrameKey, &frame)
	return frame, err
}

func (s Store) SaveWindowFrame(ctx context.Context, frame WindowFrame) error {
	return s.saveDocument(ctx, windowFrameKey, frame)
}

func (s Store) readDocument(ctx context.Context, key string, document any) error {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("reading setting %q: %w", key, ErrNotSaved)
	}
	if err != nil {
		return fmt.Errorf("reading setting %q: %w", key, err)
	}
	if err := json.Unmarshal([]byte(value), document); err != nil {
		return fmt.Errorf("decoding setting %q: %w", key, err)
	}
	return nil
}

func (s Store) saveDocument(ctx context.Context, key string, document any) error {
	value, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("encoding setting %q: %w", key, err)
	}
	return s.save(ctx, key, string(value))
}

func (s Store) save(ctx context.Context, key string, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`,
		key,
		value,
	)
	return err
}
