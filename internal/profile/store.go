package profile

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"
)

const (
	selectColumns = `SELECT id, document FROM profiles`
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

func (s Store) List(ctx context.Context) (profiles []Profile, err error) {
	profiles, err = readBuiltIns()
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, selectColumns+` ORDER BY name COLLATE NOCASE, created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("listing the profiles: %w", err)
	}
	defer func() {
		err = errors.Join(err, rows.Close())
	}()

	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("listing the profiles: %w", err)
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing the profiles: %w", err)
	}
	return profiles, nil
}

func (s Store) Fetch(ctx context.Context, id string) (Profile, error) {
	if isBuiltInID(id) {
		return readBuiltIn(id)
	}
	p, err := scan(s.db.QueryRowContext(ctx, selectColumns+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Profile{}, fmt.Errorf("fetching profile %s: %w", id, ErrNotFound)
	}
	if err != nil {
		return Profile{}, fmt.Errorf("fetching profile %s: %w", id, err)
	}
	return p, nil
}

// Create gives the profile its own id and a free name, so a copy or an import never replaces another one.
func (s Store) Create(ctx context.Context, p Profile) (Profile, error) {
	p = p.withDefaults()
	if err := p.validate(); err != nil {
		return Profile{}, fmt.Errorf("creating a profile: %w", err)
	}
	existing, err := s.List(ctx)
	if err != nil {
		return Profile{}, fmt.Errorf("creating a profile: %w", err)
	}
	p.ID = uuid.NewV4().String()
	p.IsBuiltIn = false
	p.Name = freeName(p.Name, existing)
	encoded, err := Encode(p)
	if err != nil {
		return Profile{}, err
	}

	now := s.now().UTC().Unix()
	_, err = s.db.ExecContext(
		ctx,
		`INSERT INTO profiles (id, name, document, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		p.ID,
		p.Name,
		string(encoded),
		now,
		now,
	)
	if err != nil {
		return Profile{}, fmt.Errorf("creating a profile: %w", err)
	}
	return p, nil
}

func (s Store) Save(ctx context.Context, p Profile) error {
	if isBuiltInID(p.ID) {
		return fmt.Errorf("saving profile %s: %w", p.ID, ErrReadOnly)
	}
	p = p.withDefaults()
	if err := p.validate(); err != nil {
		return fmt.Errorf("saving profile %s: %w", p.ID, err)
	}
	encoded, err := Encode(p)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(
		ctx,
		`UPDATE profiles SET name = ?, document = ?, updated_at = ? WHERE id = ?`,
		p.Name,
		string(encoded),
		s.now().UTC().Unix(),
		p.ID,
	)
	return requireRow(result, err, "saving profile "+p.ID)
}

// AddExample ignores replace while there is room, so an example is lost only when the profile is full.
func (s Store) AddExample(ctx context.Context, id string, e Example, replace *int) (Profile, error) {
	p, err := s.Fetch(ctx, id)
	if err != nil {
		return Profile{}, fmt.Errorf("adding an example: %w", err)
	}
	p.Examples = p.examplesWith(e, replace)
	if err := s.Save(ctx, p); err != nil {
		return Profile{}, fmt.Errorf("adding an example: %w", err)
	}
	return p, nil
}

func (s Store) Delete(ctx context.Context, id string) error {
	if isBuiltInID(id) {
		return fmt.Errorf("deleting profile %s: %w", id, ErrReadOnly)
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM profiles WHERE id = ?`, id)
	return requireRow(result, err, "deleting profile "+id)
}

func requireRow(result sql.Result, err error, operation string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	if changed == 0 {
		return fmt.Errorf("%s: %w", operation, ErrNotFound)
	}
	return nil
}

func freeName(name string, existing []Profile) string {
	free, base, suffix := name, name, 2
	if i := strings.LastIndexByte(name, ' '); i > 0 {
		if last, err := strconv.ParseUint(name[i+1:], 10, 16); err == nil {
			base, suffix = name[:i], int(last)+1
		}
	}
	for ; ; suffix++ {
		isTaken := slices.ContainsFunc(existing, func(p Profile) bool {
			return p.Name == free
		})
		if !isTaken {
			return free
		}
		free = fmt.Sprintf("%s %d", base, suffix)
	}
}

func scan(row scanner) (Profile, error) {
	var id, encoded string
	if err := row.Scan(&id, &encoded); err != nil {
		return Profile{}, err
	}
	p, err := Decode([]byte(encoded))
	if err != nil {
		return Profile{}, err
	}
	p.ID = id
	return p, nil
}
