package fetch

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/lupuscoding/mfr/internal/store"
)

// storeAPI is the store surface the syncer needs. It is defined on the
// consumer side so the syncer depends on an abstraction rather than
// the SQLite implementation.
type storeAPI interface {
	ListFeeds(ctx context.Context) ([]store.Feed, error)
	UpsertEntries(ctx context.Context, feedID int64, entries []store.Entry) error
	SetFeedResult(ctx context.Context, id int64, fetchedAt time.Time, fetchErr string) error
	UpdateFeedMeta(ctx context.Context, id int64, title, siteURL string) error
}

// Syncer brings the store in line with the remote feeds.
type Syncer struct {
	store  storeAPI
	client *Client
}

// NewSyncer returns a syncer that reads and writes st via client.
func NewSyncer(st storeAPI, client *Client) *Syncer {
	return &Syncer{store: st, client: client}
}

// Sync fetches every feed once. A feed's fetch failure is recorded in
// the store and does not stop the run; only store failures and
// cancellation abort it (individually reported errors are joined).
func (s *Syncer) Sync(ctx context.Context) error {
	feeds, err := s.store.ListFeeds(ctx)
	if err != nil {
		return fmt.Errorf("fetch: list feeds: %w", err)
	}
	var errs []error
	for _, f := range feeds {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.syncFeed(ctx, f); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// syncFeed refreshes one feed: remote content wins for metadata and
// entries, while read state stays untouched (store's job).
func (s *Syncer) syncFeed(ctx context.Context, f store.Feed) error {
	at := time.Now()
	parsed, err := s.client.Fetch(ctx, f.URL)
	if err != nil {
		// The failure belongs to this feed only: record it and let the
		// caller continue with the remaining feeds.
		return s.store.SetFeedResult(ctx, f.ID, at, err.Error())
	}
	if err := s.store.UpdateFeedMeta(ctx, f.ID, parsed.Title, parsed.SiteURL); err != nil {
		return fmt.Errorf("fetch: update feed %d: %w", f.ID, err)
	}
	if err := s.store.UpsertEntries(ctx, f.ID, parsed.Entries); err != nil {
		return fmt.Errorf("fetch: upsert entries of feed %d: %w", f.ID, err)
	}
	return s.store.SetFeedResult(ctx, f.ID, at, "")
}

// Run performs an initial sync and then repeats it every interval,
// logging failures, until ctx is canceled. onSync, if non-nil, is
// called after every sync with its result: the scheduler runs outside
// the bridge, so this is how the UI learns about startup and
// background syncs.
func (s *Syncer) Run(ctx context.Context, interval time.Duration, onSync func(error)) {
	report := func() {
		err := s.Sync(ctx)
		if err != nil {
			log.Printf("fetch: sync: %v", err)
		}
		if onSync != nil {
			onSync(err)
		}
	}
	report()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			report()
		}
	}
}
