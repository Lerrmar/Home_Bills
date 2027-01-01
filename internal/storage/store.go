package storage

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"github.com/Lerrmar/Home_Bills/internal/importer"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

const SchemaVersion = 10

var migrationFiles = []string{"migrations/001_preferences.sql", "migrations/002_catalog.sql", "migrations/003_documents.sql", "migrations/004_recognition.sql", "migrations/005_paymentqr.sql", "migrations/006_payments.sql", "migrations/007_automation.sql", "migrations/008_folder_watch.sql", "migrations/009_notifications.sql", "migrations/010_meters.sql"}

type Store struct {
	db  *sql.DB
	dir string
}

// DefaultDir uses LOCALAPPDATA on Windows through os.UserCacheDir.
func DefaultDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "HomeBills"), nil
}

// Open accepts an explicit directory so tests can run on a disposable profile.
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("empty storage directory")
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir = absolute
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err = importer.WatchDirectory(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "homebills.sqlite3")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err = importer.ValidateLocalFile(path + suffix); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// A single connection keeps PRAGMAs consistent and avoids competing writers.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	fail := func(err error) (*Store, error) { _ = db.Close(); return nil, err }
	if _, err = db.ExecContext(ctx, "PRAGMA busy_timeout = 5000"); err != nil {
		return fail(err)
	}
	if _, err = db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return fail(err)
	}
	if _, err = db.ExecContext(ctx, "PRAGMA trusted_schema=OFF; PRAGMA synchronous=FULL"); err != nil {
		return fail(err)
	}
	if err = migrate(ctx, db); err != nil {
		return fail(err)
	}
	return &Store{db: db, dir: dir}, nil
}

func migrate(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version < 0 || version > len(migrationFiles) {
		return fmt.Errorf("unsupported schema version %d", version)
	}
	for i := version; i < len(migrationFiles); i++ {
		body, err := migrations.ReadFile(migrationFiles[i])
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err = tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Preferences(ctx context.Context) (domain.Preferences, error) {
	var p domain.Preferences
	err := s.db.QueryRowContext(ctx, "SELECT theme, period FROM preferences WHERE id=1").Scan(&p.Theme, &p.Period)
	if err != nil {
		return p, err
	}
	return p, p.Validate()
}

func (s *Store) SavePreferences(ctx context.Context, p domain.Preferences) error {
	if err := p.Validate(); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "UPDATE preferences SET theme=?, period=? WHERE id=1", p.Theme, p.Period)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("preferences row missing")
	}
	return nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) CheckIntegrity(ctx context.Context) error {
	var status string
	if e := s.db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&status); e != nil {
		return e
	}
	if status != "ok" {
		return errors.New("Обнаружена ошибка SQLite")
	}
	return noRows(ctx, s.db, "PRAGMA foreign_key_check")
}
