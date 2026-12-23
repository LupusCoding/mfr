// Package store persists feeds and entries in a SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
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
	ID   int64
	URL  string
	Name string // user-set display name; empty falls back to Title
	// Filter is include-only: only entries whose title contains it
	// (case-insensitive substring) are stored. Empty keeps everything.
	Filter string
	// FilterContent widens the match to the entry's tag-stripped
	// content as well. Off (the column default) matches the title
	// only, exactly like before this option existed.
	FilterContent bool
	Title         string
	SiteURL       string
	LastFetchedAt time.Time // zero if never fetched
	LastError     string    // last fetch failure, empty if healthy
	// Watermark is the newest entry date ever seen from the feed.
	// Syncs only store entries newer than it, so a widened retention
	// window cannot flood the list with old unread entries. Zero if
	// the feed has no dated entries yet (its full history loads).
	Watermark time.Time
	// FolderID is the folder holding the feed; RootFolderID for
	// feeds the user placed nowhere ("no folder" in the dialog).
	FolderID int64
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
	// Starred marks an article the reader wants to keep: the star
	// shows instead of the unread dot, and pruning skips it.
	Starred bool
}

// Store is a SQLite-backed repository for feeds and entries.
type Store struct {
	db *sql.DB
}

// schema is applied on Open. Statements are executed individually
// because drivers differ in whether Exec accepts multiple statements.
// "filter" is quoted because it is a SQLite keyword (the FILTER clause
// of aggregate and window functions).
var schema = []string{
	`CREATE TABLE IF NOT EXISTS folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		parent_id INTEGER REFERENCES folders(id),
		UNIQUE(parent_id, name)
	)`,
	`CREATE TABLE IF NOT EXISTS feeds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		url TEXT NOT NULL,
		name TEXT NOT NULL DEFAULT '',
		"filter" TEXT NOT NULL DEFAULT '',
		title TEXT NOT NULL DEFAULT '',
		site_url TEXT NOT NULL DEFAULT '',
		last_fetched_at INTEGER,
		last_error TEXT NOT NULL DEFAULT '',
		watermark INTEGER NOT NULL DEFAULT 0,
		folder_id INTEGER NOT NULL DEFAULT 1,
		filter_content INTEGER NOT NULL DEFAULT 0,
		UNIQUE(url, name, "filter", filter_content)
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
		starred INTEGER NOT NULL DEFAULT 0,
		UNIQUE(feed_id, guid)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_entries_feed_published
		ON entries(feed_id, published_at DESC)`,
	// Search index (milestone 21): rowid is entries.id, so lookups
	// join back to the entry. Written beside the entry upsert; the
	// trigger keeps every delete path (prune, feed/folder cascade)
	// consistent without Go code at each site.
	`CREATE VIRTUAL TABLE IF NOT EXISTS entries_fts USING fts5(title, body)`,
	`CREATE TRIGGER IF NOT EXISTS entries_fts_delete AFTER DELETE ON entries
		BEGIN DELETE FROM entries_fts WHERE rowid = OLD.id; END`,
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
	// Before migrate: the folder_id column added below defaults to the
	// root row, so it must exist by then.
	if err := s.seedRootFolder(ctx); err != nil {
		return err
	}
	return s.migrate(ctx)
}

// migrate adds columns introduced after the first release. SQLite has
// no ADD COLUMN IF NOT EXISTS, so each column is checked first.
func (s *Store) migrate(ctx context.Context) error {
	// The watermark backfill runs in the same transaction as the
	// ALTER: an existing feed starts at its newest cached entry, so
	// the first sync after upgrading only adds genuinely new entries
	// instead of reloading the whole feed as unread.
	if err := s.addColumn(ctx, "feeds", "watermark",
		`watermark INTEGER NOT NULL DEFAULT 0`,
		`UPDATE feeds SET watermark = COALESCE(
			(SELECT MAX(e.published_at) FROM entries e
			 WHERE e.feed_id = feeds.id AND e.published_at > 0), 0)`); err != nil {
		return err
	}
	if err := s.addColumn(ctx, "entries", "starred", `starred INTEGER NOT NULL DEFAULT 0`, ""); err != nil {
		return err
	}
	// folder_id has no REFERENCES clause: SQLite refuses to add one
	// later ("Cannot add a REFERENCES column with non-NULL default"),
	// and a fresh database must keep the same shape as a migrated
	// one. The store guards the reference in code instead.
	if err := s.addColumn(ctx, "feeds", "folder_id",
		`folder_id INTEGER NOT NULL DEFAULT `+strconv.FormatInt(RootFolderID, 10), ""); err != nil {
		return err
	}
	// Last: rebuildFeeds copies the watermark and folder_id columns,
	// so they have to exist by then. It also performs the uniqueness
	// change below (missing filter_content column). Fresh databases
	// already have the final feeds shape and skip the rebuild.
	if err := s.rebuildFeeds(ctx); err != nil {
		return err
	}
	// After rebuildFeeds: it recreates feeds, never entries, so the
	// index state is untouched either way — but running last keeps
	// the migration order easy to read.
	return s.backfillSearchIndex(ctx)
}

// rebuildFeeds upgrades a pre-subscription database to name/filter
// columns, and any database whose feeds table lacks filter_content,
// with UNIQUE(url, name, filter, filter_content) instead of
// UNIQUE(url, name, filter). SQLite cannot alter a table constraint,
// so the table is recreated and its rows copied. It only runs when
// the filter_content column is missing; fresh databases get the
// final shape from schema.
func (s *Store) rebuildFeeds(ctx context.Context) error {
	has, err := hasColumn(ctx, s.db, "feeds", "filter_content")
	if err != nil || has {
		return err
	}
	// DROP TABLE with foreign keys enabled performs an implicit
	// DELETE that would cascade into entries, so enforcement is
	// suspended for the rebuild — SQLite's documented procedure for
	// schema changes. The pragma is connection-scoped and a no-op
	// inside a transaction; the store runs on a single connection,
	// so it cannot race with another user of the database.
	if _, err := s.db.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("store: migrate feeds: %w", err)
	}
	err = s.rebuildFeedsTx(ctx)
	if _, perr := s.db.ExecContext(ctx, `PRAGMA foreign_keys = ON`); perr != nil {
		if err == nil {
			err = fmt.Errorf("store: migrate feeds: restore foreign_keys: %w", perr)
		} else {
			err = fmt.Errorf("%w (restore foreign_keys: %v)", err, perr)
		}
	}
	return err
}

// rebuildFeedsTx recreates the feeds table with the new shape and
// copies every row, preserving row ids so entries keep pointing at
// their feed. A pre-subscription table has no name or filter columns
// to read (they are blanked); a released database has both and must
// keep them — only filter_content starts at its default.
func (s *Store) rebuildFeedsTx(ctx context.Context) error {
	hasName, err := hasColumn(ctx, s.db, "feeds", "name")
	if err != nil {
		return fmt.Errorf("store: migrate feeds: %w", err)
	}
	nameCol, filterCol := `name`, `"filter"`
	if !hasName {
		nameCol, filterCol = `''`, `''`
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: migrate feeds: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range []string{
		`CREATE TABLE feeds_migrated (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			"filter" TEXT NOT NULL DEFAULT '',
			title TEXT NOT NULL DEFAULT '',
			site_url TEXT NOT NULL DEFAULT '',
			last_fetched_at INTEGER,
			last_error TEXT NOT NULL DEFAULT '',
			watermark INTEGER NOT NULL DEFAULT 0,
			folder_id INTEGER NOT NULL DEFAULT 1,
			filter_content INTEGER NOT NULL DEFAULT 0,
			UNIQUE(url, name, "filter", filter_content)
		)`,
		`INSERT INTO feeds_migrated (id, url, name, "filter", title, site_url,
			last_fetched_at, last_error, watermark, folder_id, filter_content)
			SELECT id, url, ` + nameCol + `, ` + filterCol + `, title, site_url,
			last_fetched_at, last_error, watermark, folder_id, 0 FROM feeds`,
		`DROP TABLE feeds`,
		`ALTER TABLE feeds_migrated RENAME TO feeds`,
	} {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("store: migrate feeds: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: migrate feeds: %w", err)
	}
	return nil
}

// backfillSearchIndex creates index rows for entries that predate the
// search index or whose indexing was interrupted. The count comparison
// is the fast path: a healthy database has exactly one index row per
// entry, so the NOT EXISTS scan only runs when they differ. Missing
// rows are stripped and inserted in batches — the store runs on a
// single connection, so a query's rows must be read and closed before
// the inserts can start, and batching bounds what a first run on a
// large library holds in memory. Interrupted runs resume: the counts
// still differ on the next Open.
func (s *Store) backfillSearchIndex(ctx context.Context) error {
	var entries, indexed int
	if err := s.db.QueryRowContext(ctx,
		`SELECT (SELECT COUNT(*) FROM entries), (SELECT COUNT(*) FROM entries_fts)`).
		Scan(&entries, &indexed); err != nil {
		return fmt.Errorf("store: search index: %w", err)
	}
	if entries == indexed {
		return nil
	}
	const batch = 500
	for {
		var missing []searchRow
		rows, err := s.db.QueryContext(ctx,
			`SELECT id, title, content_html FROM entries e
			 WHERE NOT EXISTS (SELECT 1 FROM entries_fts f WHERE f.rowid = e.id)
			 ORDER BY id LIMIT ?`, batch)
		if err != nil {
			return fmt.Errorf("store: search index scan: %w", err)
		}
		for rows.Next() {
			var (
				p    searchRow
				html string
			)
			if err := rows.Scan(&p.id, &p.title, &html); err != nil {
				_ = rows.Close()
				return fmt.Errorf("store: search index scan: %w", err)
			}
			p.body = StripHTML(html)
			missing = append(missing, p)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: search index scan: %w", err)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("store: search index scan: %w", err)
		}
		if len(missing) == 0 {
			return nil
		}
		if err := s.insertSearchRows(ctx, missing); err != nil {
			return err
		}
	}
}

// searchRow is one backfill unit: an entry's id and the text the
// search index stores for it.
type searchRow struct {
	id    int64
	title string
	body  string
}

// insertSearchRows writes one batch of backfill rows in a single
// transaction, so a crash leaves either the whole batch or none of it.
func (s *Store) insertSearchRows(ctx context.Context, rows []searchRow) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: search index backfill: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO entries_fts(rowid, title, body) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("store: search index backfill: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, r.id, r.title, r.body); err != nil {
			return fmt.Errorf("store: search index backfill: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: search index backfill: %w", err)
	}
	return nil
}

// addColumn adds column to table when it is missing, running the
// optional backfill statement in the same transaction so a partial
// migration cannot be mistaken for a completed one. table, column,
// and decl are package constants, never user input.
func (s *Store) addColumn(ctx context.Context, table, column, decl, backfill string) error {
	has, err := hasColumn(ctx, s.db, table, column)
	if err != nil || has {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: migrate %s.%s: %w", table, column, err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `ALTER TABLE `+table+` ADD COLUMN `+decl); err != nil {
		return fmt.Errorf("store: migrate %s.%s: %w", table, column, err)
	}
	if backfill != "" {
		if _, err := tx.ExecContext(ctx, backfill); err != nil {
			return fmt.Errorf("store: migrate %s.%s: %w", table, column, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: migrate %s.%s: %w", table, column, err)
	}
	return nil
}

// hasColumn reports whether table has the given column.
func hasColumn(ctx context.Context, db *sql.DB, table, column string) (bool, error) {
	// table is a package constant, never user input.
	rows, err := db.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return false, fmt.Errorf("store: describe %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			cid, notnull, pk int
			name, typ        string
			dflt             any // default is NULL, a number, or a quoted literal
		)
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return false, fmt.Errorf("store: describe %s: %w", table, err)
		}
		if name == column {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("store: describe %s: %w", table, err)
	}
	return false, nil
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
