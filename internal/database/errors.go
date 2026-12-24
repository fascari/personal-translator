package database

import "fmt"

type (
	ErrNewerSchema struct {
		Found int
		Known int
	}

	ErrMigration struct {
		Version int
		Err     error
	}
)

func (e ErrNewerSchema) Error() string {
	return fmt.Sprintf("database schema version %d is newer than the %d this app knows", e.Found, e.Known)
}

func (ErrNewerSchema) Is(target error) bool {
	_, ok := target.(ErrNewerSchema)
	return ok
}

func (e ErrMigration) Error() string {
	return fmt.Sprintf("migration %d: %s", e.Version, e.Err)
}

func (ErrMigration) Is(target error) bool {
	_, ok := target.(ErrMigration)
	return ok
}

func (e ErrMigration) Unwrap() error {
	return e.Err
}
