// Package store provides a small SQLite-backed key/value store for persistence
// (last queue, search keyword, etc.). Uses pure-Go modernc.org/sqlite so no cgo
// toolchain is required and cross-compilation stays simple.
package store

import (
	"database/sql"
	"errors"

	_ "modernc.org/sqlite"
)

// Store wraps a SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the SQLite database at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS kv (k TEXT PRIMARY KEY, v TEXT)`); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Set upserts a key/value pair.
func (s *Store) Set(k, v string) error {
	_, err := s.db.Exec(`INSERT INTO kv(k, v) VALUES(?, ?) ON CONFLICT(k) DO UPDATE SET v = excluded.v`, k, v)
	return err
}

// Get returns the value for a key and whether it existed.
func (s *Store) Get(k string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT v FROM kv WHERE k = ?`, k).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }
