package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// AddFeed inserts a new feed subscription and returns it with its ID.
// It fails with ErrFeedExists if the URL is already subscribed.
func (s *Store) AddFeed(ctx context.Context, url, title, siteURL string) (*Feed, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO feeds (url, title, site_url) VALUES (?, ?, ?)`,
		url, title, siteURL)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, fmt.Errorf("%w: %s", ErrFeedExists, url)
		}
		return nil, fmt.Errorf("store: add feed: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("store: add feed: %w", err)
	}
	return &Feed{ID: id, URL: url, Title: title, SiteURL: siteURL}, nil
}

// GetFeed returns the feed with the given ID, or ErrNotFound.
func (s *Store) GetFeed(ctx context.Context, id int64) (*Feed, error) {
	row := s.db.QueryRowContext(ctx,
		`SELECT id, url, title, site_url, last_fetched_at, last_error, watermark
		 FROM feeds WHERE id = ?`, id)
	f, err := scanFeed(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: feed %d", ErrNotFound, id)
	}
	if err != nil {
		return nil, fmt.Errorf("store: get feed: %w", err)
	}
	return f, nil
}

// ListFeeds returns all feeds in subscription order.
func (s *Store) ListFeeds(ctx context.Context) ([]Feed, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, url, title, site_url, last_fetched_at, last_error, watermark
		 FROM feeds ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: list feeds: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var feeds []Feed
	for rows.Next() {
		f, err := scanFeed(rows)
		if err != nil {
			return nil, fmt.Errorf("store: list feeds: %w", err)
		}
		feeds = append(feeds, *f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list feeds: %w", err)
	}
	return feeds, nil
}

// DeleteFeed removes a feed and, via cascade, all of its entries.
// It fails with ErrNotFound if the feed does not exist.
func (s *Store) DeleteFeed(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM feeds WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("store: delete feed: %w", err)
	}
	return affectedOne(res, fmt.Errorf("%w: feed %d", ErrNotFound, id))
}

// SetFeedResult records the outcome of a fetch run: when the feed was
// last attempted and the error message ("" when the fetch succeeded).
func (s *Store) SetFeedResult(ctx context.Context, id int64, fetchedAt time.Time, fetchErr string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE feeds SET last_fetched_at = ?, last_error = ? WHERE id = ?`,
		toUnix(fetchedAt), fetchErr, id)
	if err != nil {
		return fmt.Errorf("store: set feed result: %w", err)
	}
	return affectedOne(res, fmt.Errorf("%w: feed %d", ErrNotFound, id))
}

// UpdateFeedMeta refreshes the metadata discovered during a fetch.
// Empty values overwrite existing ones; the last parse wins.
func (s *Store) UpdateFeedMeta(ctx context.Context, id int64, title, siteURL string) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE feeds SET title = ?, site_url = ? WHERE id = ?`,
		title, siteURL, id)
	if err != nil {
		return fmt.Errorf("store: update feed meta: %w", err)
	}
	return affectedOne(res, fmt.Errorf("%w: feed %d", ErrNotFound, id))
}

// SetFeedWatermark records the newest entry date ever seen from the
// feed. Syncs compare fetched entries against it to store only what
// the cache does not have yet. It fails with ErrNotFound for an
// unknown feed.
func (s *Store) SetFeedWatermark(ctx context.Context, id int64, at time.Time) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE feeds SET watermark = ? WHERE id = ?`, toUnix(at), id)
	if err != nil {
		return fmt.Errorf("store: set feed watermark: %w", err)
	}
	return affectedOne(res, fmt.Errorf("%w: feed %d", ErrNotFound, id))
}

func scanFeed(row interface{ Scan(...any) error }) (*Feed, error) {
	var (
		f         Feed
		fetchedAt sql.NullInt64
		watermark int64
	)
	if err := row.Scan(&f.ID, &f.URL, &f.Title, &f.SiteURL, &fetchedAt, &f.LastError, &watermark); err != nil {
		return nil, err
	}
	if fetchedAt.Valid {
		f.LastFetchedAt = fromUnix(fetchedAt.Int64)
	}
	f.Watermark = fromUnix(watermark)
	return &f, nil
}

func affectedOne(res sql.Result, notFound error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: rows affected: %w", err)
	}
	if n == 0 {
		return notFound
	}
	return nil
}
