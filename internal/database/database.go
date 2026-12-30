package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"syscall"
	"time"

	// Registers the "sqlite" driver that sql.Open uses below.
	_ "modernc.org/sqlite"
)

const (
	dirMode  os.FileMode = 0o700
	fileMode os.FileMode = 0o600

	lockRetry = 20 * time.Millisecond
)

func Open(ctx context.Context, dbPath string) (*sql.DB, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return nil, err
	}
	unlock, err := lockDir(ctx, dir)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = unlock()
	}()
	return openLocked(ctx, dbPath)
}

// lockDir keeps other processes out until unlock is called. SQLite's own locks
// do not cover the creation of the file or the switch to WAL.
func lockDir(ctx context.Context, dir string) (unlock func() error, err error) {
	// Left open on success, because closing it releases the lock.
	//noinspection GoResourceLeak
	folder, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	if err := waitForLock(ctx, int(folder.Fd())); err != nil {
		return nil, errors.Join(err, folder.Close())
	}
	return folder.Close, nil
}

func waitForLock(ctx context.Context, fd int) error {
	ticker := time.NewTicker(lockRetry)
	defer ticker.Stop()

	for {
		err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func openLocked(ctx context.Context, dbPath string) (*sql.DB, error) {
	if err := createFile(dbPath); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", dsn(dbPath))
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

func createFile(dbPath string) error {
	root, err := os.OpenRoot(filepath.Dir(dbPath))
	if err != nil {
		return err
	}
	file, err := root.OpenFile(filepath.Base(dbPath), os.O_CREATE|os.O_RDWR, fileMode)
	if err != nil {
		return errors.Join(err, root.Close())
	}
	return errors.Join(
		file.Chmod(fileMode),
		file.Close(),
		restrictExisting(root, filepath.Base(dbPath)+"-wal"),
		restrictExisting(root, filepath.Base(dbPath)+"-shm"),
		root.Close(),
	)
}

func restrictExisting(root *os.Root, name string) error {
	err := root.Chmod(name, fileMode)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func dsn(dbPath string) string {
	query := url.Values{}
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "journal_mode(WAL)")
	// Otherwise the text of a deleted history entry stays readable in the file.
	query.Add("_pragma", "secure_delete(ON)")
	// Otherwise a transaction that reads before it writes fails at once when another one is writing,
	// because SQLite does not apply busy_timeout there.
	query.Add("_txlock", "immediate")
	u := url.URL{
		Scheme:   "file",
		Path:     dbPath,
		RawQuery: query.Encode(),
	}
	return u.String()
}
