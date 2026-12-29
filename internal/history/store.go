package history

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	pageSize = 50

	selectColumns = `
		SELECT id, created_at, operation, source_language, target_language, tone, profile, provider, model, source, result, rating
		FROM history_entries`
)

type (
	Preferences interface {
		SavesHistory(ctx context.Context) (bool, error)
	}

	Query struct {
		Search string
		Before int64
	}

	Page struct {
		Entries []Entry
		HasMore bool
	}

	Store struct {
		db          *sql.DB
		now         func() time.Time
		preferences Preferences
	}
)

func NewStore(db *sql.DB, now func() time.Time, preferences Preferences) Store {
	return Store{
		db:          db,
		now:         now,
		preferences: preferences,
	}
}

// SaveIfEnabled replaces the entry that e.ID names while it exists, so refining does not add one for each step.
// It returns no id while the history is off, because there is no entry to rate.
func (s Store) SaveIfEnabled(ctx context.Context, e Entry) (id int64, err error) {
	isOn, err := s.preferences.SavesHistory(ctx)
	if err != nil {
		return 0, fmt.Errorf("reading whether to save history: %w", err)
	}
	if !isOn {
		return 0, nil
	}
	id, err = s.saveWhileEnabled(ctx, e)
	if err != nil {
		return 0, fmt.Errorf("saving a history entry: %w", err)
	}
	return id, nil
}

func (s Store) saveWhileEnabled(ctx context.Context, e Entry) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	// Does nothing after a commit, and otherwise the original error matters more.
	defer func() {
		_ = tx.Rollback()
	}()

	id, err := s.replaceOrInsert(ctx, tx, e)
	if err != nil {
		return 0, err
	}
	// Read again now that the write blocks others, because the user may have just turned it off and cleared it.
	isOn, err := s.preferences.SavesHistory(ctx)
	if err != nil || !isOn {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if id == e.ID {
		s.eraseFromLog(ctx)
	}
	return id, nil
}

func (s Store) replaceOrInsert(ctx context.Context, tx *sql.Tx, e Entry) (int64, error) {
	replaced, err := tx.ExecContext(ctx, `
		UPDATE history_entries
		SET tone = ?, profile = ?, provider = ?, model = ?, result = ?, rating = ?
		WHERE id = ?`,
		e.Tone,
		e.Profile,
		e.Provider,
		e.Model,
		e.Result,
		// The old rating was given to the result that this one takes the place of, so it goes too.
		Unrated,
		e.ID,
	)
	if err != nil {
		return 0, err
	}
	count, err := replaced.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count > 0 {
		return e.ID, nil
	}

	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO history_entries
			(created_at, operation, source_language, target_language, tone, profile, provider, model, source, result)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.now().UTC().Unix(),
		e.Operation,
		e.SourceLanguage,
		e.TargetLanguage,
		e.Tone,
		e.Profile,
		e.Provider,
		e.Model,
		e.Source,
		e.Result,
	)
	if err != nil {
		return 0, err
	}
	return inserted.LastInsertId()
}

func (s Store) Rate(ctx context.Context, id int64, rating Rating) error {
	if err := rating.validate(); err != nil {
		return fmt.Errorf("rating history entry %d: %w", id, err)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE history_entries SET rating = ? WHERE id = ?`, rating, id)
	if err != nil {
		return fmt.Errorf("rating history entry %d: %w", id, err)
	}
	rated, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("rating history entry %d: %w", id, err)
	}
	if rated == 0 {
		return fmt.Errorf("rating history entry %d: %w", id, ErrNotFound)
	}
	return nil
}

func (s Store) List(ctx context.Context, q Query) (page Page, err error) {
	statement := selectColumns + ` WHERE id < ?`
	args := []any{cmp.Or(q.Before, math.MaxInt64)}
	if match := matchEveryWord(q.Search); match != "" {
		statement += ` AND id IN (SELECT rowid FROM history_search WHERE history_search MATCH ?)`
		args = append(args, match)
	}
	rows, err := s.db.QueryContext(ctx, statement+` ORDER BY id DESC LIMIT ?`, append(args, pageSize+1)...)
	if err != nil {
		return Page{}, fmt.Errorf("listing the history: %w", err)
	}
	defer func() {
		err = errors.Join(err, rows.Close())
	}()

	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return Page{}, fmt.Errorf("listing the history: %w", err)
		}
		page.Entries = append(page.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return Page{}, fmt.Errorf("listing the history: %w", err)
	}
	if len(page.Entries) > pageSize {
		page.Entries = page.Entries[:pageSize]
		page.HasMore = true
	}
	return page, nil
}

func (s Store) Delete(ctx context.Context, id int64) error {
	deleted, err := s.erase(ctx, `DELETE FROM history_entries WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("deleting history entry %d: %w", id, err)
	}
	if deleted == 0 {
		return fmt.Errorf("deleting history entry %d: %w", id, ErrNotFound)
	}
	return nil
}

func (s Store) Clear(ctx context.Context) error {
	if _, err := s.erase(ctx, `DELETE FROM history_entries`); err != nil {
		return fmt.Errorf("clearing the history: %w", err)
	}
	return nil
}

func (s Store) DeleteExpired(ctx context.Context, retention Retention) error {
	days, err := retention.days()
	if err != nil {
		return err
	}
	if days == 0 {
		return nil
	}
	oldest := s.now().UTC().Add(-time.Duration(days) * 24 * time.Hour).Unix()
	if _, err := s.erase(ctx, `DELETE FROM history_entries WHERE created_at < ?`, oldest); err != nil {
		return fmt.Errorf("deleting history older than %d days: %w", days, err)
	}
	return nil
}

func (s Store) erase(ctx context.Context, statement string, args ...any) (int64, error) {
	result, err := s.db.ExecContext(ctx, statement, args...)
	if err != nil {
		return 0, err
	}
	s.eraseFromLog(ctx)
	return result.RowsAffected()
}

// eraseFromLog runs a checkpoint, because until then the log still holds the text that was removed.
// A blocked or failed one is dropped, because closing the database runs it again.
func (s Store) eraseFromLog(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`)
}

// matchEveryWord quotes each word, because FTS5 would read a bare "-" or OR as an operator.
func matchEveryWord(search string) string {
	var words []string
	for word := range strings.FieldsSeq(search) {
		words = append(words, `"`+strings.ReplaceAll(word, `"`, `""`)+`"*`)
	}
	return strings.Join(words, " ")
}

func scan(rows *sql.Rows) (Entry, error) {
	var (
		e         Entry
		createdAt int64
	)
	err := rows.Scan(
		&e.ID,
		&createdAt,
		&e.Operation,
		&e.SourceLanguage,
		&e.TargetLanguage,
		&e.Tone,
		&e.Profile,
		&e.Provider,
		&e.Model,
		&e.Source,
		&e.Result,
		&e.Rating,
	)
	e.CreatedAt = time.Unix(createdAt, 0).UTC()
	return e, err
}
