package database

import "fmt"

type (
	ErrNewerSchema struct {
		Found int64
		Known int64
	}
)

func (e ErrNewerSchema) Error() string {
	return fmt.Sprintf("database schema version %d is newer than the %d this app knows", e.Found, e.Known)
}
