// Package store persists feeds and entries in a SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Errors returned by the store.
var (
	ErrNotFound   = errors.New("store: not found")
	ErrFeedExists = errors.New("store: feed already exists")
	ErrEmptyGUID  = errors.New("store: empty entry guid")
)

// Feed is a subscribed feed source.
type Feed struct {
	ID            int64
	URL           string
	Title         string
	SiteURL       string
	LastFetchedAt time.Time // zero if never fetched
	LastError     string    // last fetch failure, empty if healthy
}

// Entry is a single article within a feed.
type Entry struct {
	ID          int64
	FeedID      int64
	GUID        string
	Title       string
	Link        string
	Author      string
	PublishedAt time.Time
	ContentHTML string
	IsRead      bool
}

// Store is a SQLite-backed repository for feeds and entries.
type Store struct {
	db *sql.DB
}

// schema is applied on Open. Statements are executed individually
// because drivers differ in whether Exec accepts multiple statements.
var schema = []string{
	`CREATE TABLE IF NOT EXISTS feeds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL DEFAULT '',
		site_url TEXT NOT NULL DEFAULT '',
		last_fetched_at INTEGER,
		last_error TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS entries (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		feed_id INTEGER NOT NULL REFERENCES feeds(id) ON DELETE CASCADE,
		guid TEXT NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		link TEXT NOT NULL DEFAULT '',
		author TEXT NOT NULL DEFAULT '',
		published_at INTEGER NOT NULL DEFAULT 0,
		content_html TEXT NOT NULL DEFAULT '',
		is_read INTEGER NOT NULL DEFAULT 0,
		UNIQUE(feed_id, guid)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_entries_feed_published
		ON entries(feed_id, published_at DESC)`,
}

// Open opens the database at path, creating it if necessary, and ensures
// the schema exists. Use ":memory:" for an ephemeral database.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	// One connection serializes access so the sync goroutine and UI
	// queries never race into SQLITE_BUSY.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.setup(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) setup() error {
	ctx := context.Background()
	// PRAGMAs are connection-scoped; they must run before any statement
	// relying on them (the cascade delete needs foreign_keys).
	for _, pragma := range []string{
		`PRAGMA foreign_keys = ON`,
		`PRAGMA busy_timeout = 5000`,
	} {
		if _, err := s.db.ExecContext(ctx, pragma); err != nil {
			return fmt.Errorf("store: %s: %w", pragma, err)
		}
	}
	for _, stmt := range schema {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("store: migrate: %w", err)
		}
	}
	return nil
}

// Close releases the underlying database connection.
func (s *Store) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("store: close: %w", err)
	}
	return nil
}

// toUnix stores zero times as 0 so they read back as the zero time
// instead of a large negative unix value.
func toUnix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func fromUnix(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0).UTC()
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
