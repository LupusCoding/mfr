package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EntryFilter selects which entries ListEntries returns.
type EntryFilter struct {
	FeedID     int64 // 0 = every feed
	UnreadOnly bool
	// Query narrows the list to entries whose title or body text
	// matches it (FTS5: quoted prefix per term, ANDed). Empty (or
	// whitespace-only) leaves the list unfiltered.
	Query  string
	Limit  int // 0 = unlimited
	Offset int
}

// UpsertEntries inserts new entries and refreshes existing ones of the
// feed (matched by guid). The read state of existing entries is never
// reset by a re-sync; new rows take theirs from the entry, which is
// how backfilled history lands as read. Every row's search index
// entry is rewritten in the same transaction, so a re-sync that
// corrects a title or the content refreshes the index too. Fails if
// feedID does not exist.
func (s *Store) UpsertEntries(ctx context.Context, feedID int64, entries []Entry) error {
	if len(entries) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: upsert entries: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, upsertEntrySQL)
	if err != nil {
		return fmt.Errorf("store: upsert entries: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	indexDel, err := tx.PrepareContext(ctx, `DELETE FROM entries_fts WHERE rowid = ?`)
	if err != nil {
		return fmt.Errorf("store: upsert entries: %w", err)
	}
	defer func() { _ = indexDel.Close() }()
	indexPut, err := tx.PrepareContext(ctx,
		`INSERT INTO entries_fts(rowid, title, body) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("store: upsert entries: %w", err)
	}
	defer func() { _ = indexPut.Close() }()

	for _, e := range entries {
		// An empty guid would silently collapse distinct entries into
		// one row, so reject it instead.
		if e.GUID == "" {
			return fmt.Errorf("%w (feed %d)", ErrEmptyGUID, feedID)
		}
		var read int
		if e.IsRead {
			read = 1
		}
		args := []any{feedID, e.GUID, e.Title, e.Link, e.Author, toUnix(e.PublishedAt), e.ContentHTML, read}
		var id int64
		if err := stmt.QueryRowContext(ctx, args...).Scan(&id); err != nil {
			return fmt.Errorf("store: upsert entry %q: %w", e.GUID, err)
		}
		// Delete then insert: an FTS5 rowid conflict is not an upsert
		// target, and the pair refreshes changed titles and content.
		if _, err := indexDel.ExecContext(ctx, id); err != nil {
			return fmt.Errorf("store: index entry %q: %w", e.GUID, err)
		}
		if _, err := indexPut.ExecContext(ctx, id, e.Title, StripHTML(e.ContentHTML)); err != nil {
			return fmt.Errorf("store: index entry %q: %w", e.GUID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: upsert entries: %w", err)
	}
	return nil
}

// upsertEntrySQL deliberately omits is_read from the update set so a
// re-sync never resets the reader's read state; on insert it is
// taken from the entry, which is how backfilled history lands as
// read. published_at is first-write-wins: the date is stamped once
// (undated entries get the pull time, so retention can age them out)
// and later syncs never move it — otherwise a pull-dated entry would
// be refreshed to "now" on every sync and never leave the top of the
// list. A feed correcting a date it already published is ignored.
// RETURNING id feeds the search index, which keys on the entry id.
const upsertEntrySQL = `INSERT INTO entries
	(feed_id, guid, title, link, author, published_at, content_html, is_read)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(feed_id, guid) DO UPDATE SET
		title = excluded.title,
		link = excluded.link,
		author = excluded.author,
		published_at = CASE WHEN entries.published_at = 0
			THEN excluded.published_at ELSE entries.published_at END,
		content_html = excluded.content_html
	RETURNING id`

// ListEntries returns matching entries, newest published first.
func (s *Store) ListEntries(ctx context.Context, filter EntryFilter) ([]Entry, error) {
	query, args := listEntriesQuery(filter)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: list entries: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, fmt.Errorf("store: list entries: %w", err)
		}
		entries = append(entries, *e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list entries: %w", err)
	}
	return entries, nil
}

func listEntriesQuery(f EntryFilter) (string, []any) {
	var (
		b     strings.Builder
		conds []string
		args  []any
	)
	b.WriteString(`SELECT id, feed_id, guid, title, link, author, published_at, content_html, is_read, starred FROM entries`)
	if f.FeedID != 0 {
		conds = append(conds, `feed_id = ?`)
		args = append(args, f.FeedID)
	}
	if f.UnreadOnly {
		conds = append(conds, `is_read = 0`)
	}
	if m := searchMatch(f.Query); m != "" {
		conds = append(conds,
			`id IN (SELECT rowid FROM entries_fts WHERE entries_fts MATCH ?)`)
		args = append(args, m)
	}
	if len(conds) > 0 {
		b.WriteString(` WHERE ` + strings.Join(conds, ` AND `))
	}
	b.WriteString(` ORDER BY published_at DESC, id DESC`)
	switch {
	case f.Limit > 0 && f.Offset > 0:
		b.WriteString(` LIMIT ? OFFSET ?`)
		args = append(args, f.Limit, f.Offset)
	case f.Limit > 0:
		b.WriteString(` LIMIT ?`)
		args = append(args, f.Limit)
	case f.Offset > 0:
		b.WriteString(` LIMIT -1 OFFSET ?`)
		args = append(args, f.Offset)
	}
	return b.String(), args
}

// searchMatch turns a user query into an FTS5 match expression: one
// quoted phrase-prefix per whitespace-separated term, ANDed by
// juxtaposition ("php over" → `"php"* "over"*`). Quoting makes every
// operator character in the input literal, so punctuation cannot turn
// into FTS syntax; a term without tokens ("--") matches nothing
// instead of erroring. An empty query yields "" so the caller adds no
// condition at all.
func searchMatch(query string) string {
	terms := strings.Fields(query)
	parts := make([]string, len(terms))
	for i, t := range terms {
		parts[i] = `"` + strings.ReplaceAll(t, `"`, `""`) + `"*`
	}
	return strings.Join(parts, ` `)
}

// GetEntry returns the entry with the given ID, or ErrNotFound.
func (s *Store) GetEntry(ctx context.Context, id int64) (*Entry, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, feed_id, guid, title, link, author, published_at, content_html, is_read, starred
		 FROM entries WHERE id = ?`, id)
	e, err := scanEntry(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: entry %d", ErrNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("store: get entry: %w", err)
	}
	return e, nil
}

// MarkRead sets the read state of all given entries. Unknown IDs are
// skipped without error (the UI may race with deletions).
func (s *Store) MarkRead(ctx context.Context, ids []int64, read bool) error {
	if len(ids) == 0 {
		return nil
	}
	placeholders := strings.Repeat(`?,`, len(ids)-1) + `?`
	args := make([]any, 0, len(ids)+1)
	if read {
		args = append(args, 1)
	} else {
		args = append(args, 0)
	}
	for _, id := range ids {
		args = append(args, id)
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE entries SET is_read = ? WHERE id IN (`+placeholders+`)`, args...)
	if err != nil {
		return fmt.Errorf("store: mark read: %w", err)
	}
	return nil
}

// MarkFeedRead marks every unread entry of a feed as read in a single
// statement — the bulk path must not load thousands of IDs first.
// An unknown feed ID updates nothing and returns no error, like
// re-marking an already-read entry.
func (s *Store) MarkFeedRead(ctx context.Context, feedID int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE entries SET is_read = 1 WHERE feed_id = ? AND is_read = 0`, feedID)
	if err != nil {
		return fmt.Errorf("store: mark feed read: %w", err)
	}
	return nil
}

// SetStarred stars or unstars an entry. Unknown IDs are skipped
// without error (the UI may race with deletions), like MarkRead.
func (s *Store) SetStarred(ctx context.Context, id int64, starred bool) error {
	var v int
	if starred {
		v = 1
	}
	_, err := s.db.ExecContext(ctx,
		`UPDATE entries SET starred = ? WHERE id = ?`, v, id)
	if err != nil {
		return fmt.Errorf("store: set starred: %w", err)
	}
	return nil
}

// PruneEntries deletes entries published before the cutoff and
// returns how many rows went away. It is how the retention window
// bounds storage growth. Undated entries (published_at 0) are kept:
// their age is unknown, so deleting them would be a guess. Starred
// entries are kept too — the reader flagged them as worth having.
func (s *Store) PruneEntries(ctx context.Context, publishedBefore time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM entries WHERE starred = 0 AND published_at > 0 AND published_at < ?`,
		toUnix(publishedBefore))
	if err != nil {
		return 0, fmt.Errorf("store: prune entries: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("store: prune entries: %w", err)
	}
	return n, nil
}

// UnreadCounts returns the unread entry count per feed; feeds without
// unread entries are absent from the map.
func (s *Store) UnreadCounts(ctx context.Context) (map[int64]int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT feed_id, COUNT(*) FROM entries WHERE is_read = 0 GROUP BY feed_id`)
	if err != nil {
		return nil, fmt.Errorf("store: unread counts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[int64]int)
	for rows.Next() {
		var feedID int64
		var n int
		if err := rows.Scan(&feedID, &n); err != nil {
			return nil, fmt.Errorf("store: unread counts: %w", err)
		}
		counts[feedID] = n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: unread counts: %w", err)
	}
	return counts, nil
}

func scanEntry(row interface{ Scan(...any) error }) (*Entry, error) {
	var (
		e         Entry
		published int64
		read      int64
		starred   int64
	)
	err := row.Scan(&e.ID, &e.FeedID, &e.GUID, &e.Title, &e.Link, &e.Author,
		&published, &e.ContentHTML, &read, &starred)
	if err != nil {
		return nil, err
	}
	e.PublishedAt = fromUnix(published)
	e.IsRead = read != 0
	e.Starred = starred != 0
	return &e, nil
}
