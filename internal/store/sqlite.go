package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound dikembalikan saat baris tidak ada (atau bukan milik user).
var ErrNotFound = errors.New("not found")

// Open membuka SQLite + PRAGMA + migrasi.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)", path)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(time.Hour)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if err := Migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Migrate membuat skema (idempoten). Skema mengikuti versi final my-notes:
// user_id menunjuk ke users.id my-notes (UUID) yang diforward sebagai X-User-Id,
// tanpa foreign key ke database my-notes.
func Migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS arisan_groups (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL,
			amount INTEGER NOT NULL DEFAULT 0,
			cadence TEXT NOT NULL DEFAULT 'weekly',
			next_draw_at TEXT NOT NULL,
			cycle INTEGER NOT NULL DEFAULT 1,
			race_duration_seconds INTEGER NOT NULL DEFAULT 30,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS arisan_participants (
			id TEXT PRIMARY KEY,
			group_id TEXT NOT NULL,
			name TEXT NOT NULL,
			created_at TEXT NOT NULL,
			won_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS arisan_draws (
			id TEXT PRIMARY KEY,
			group_id TEXT NOT NULL,
			participant_id TEXT NOT NULL,
			participant_name TEXT NOT NULL,
			drawn_at TEXT NOT NULL,
			cycle INTEGER NOT NULL,
			prev_next_draw_at TEXT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_arisan_groups_user
		 ON arisan_groups (user_id, created_at)`,
		`CREATE INDEX IF NOT EXISTS idx_arisan_participants_group
		 ON arisan_participants (group_id)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_arisan_participants_group_name
		 ON arisan_participants (group_id, lower(name))`,
		`CREATE INDEX IF NOT EXISTS idx_arisan_draws_group
		 ON arisan_draws (group_id, drawn_at DESC)`,
	}
	for _, stmt := range stmts {
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}
