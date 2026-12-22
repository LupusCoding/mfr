package fetch

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"golang.org/x/net/html"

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
	SetFeedWatermark(ctx context.Context, id int64, at time.Time) error
	PruneEntries(ctx context.Context, publishedBefore time.Time) (int64, error)
}

// Syncer brings the store in line with the remote feeds.
type Syncer struct {
	store  storeAPI
	client *Client
	// retention, if set, returns how long entries are kept; it is
	// called on every sync so a settings change applies immediately.
	retention func() time.Duration
	// backfill, if set, reports whether syncs may store entries
	// older than the feed's watermark (as read). Evaluated per sync.
	backfill func() bool
}

// Option configures a Syncer.
type Option func(*Syncer)

// WithRetention bounds how long entries live: older fetched entries
// are never stored, and stored ones are pruned after each sync. The
// function is evaluated per sync so the window can change at runtime.
// A non-positive duration disables pruning.
func WithRetention(age func() time.Duration) Option {
	return func(s *Syncer) { s.retention = age }
}

// WithBackfill enables loading entries older than a feed's watermark
// (marked as read) instead of only newer ones — the "load old
// entries" setting. The function is evaluated per sync so the
// setting applies without a restart.
func WithBackfill(enabled func() bool) Option {
	return func(s *Syncer) { s.backfill = enabled }
}

func (s *Syncer) loadOld() bool {
	return s.backfill != nil && s.backfill()
}

// NewSyncer returns a syncer that reads and writes st via client.
func NewSyncer(st storeAPI, client *Client, opts ...Option) *Syncer {
	s := &Syncer{store: st, client: client}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// cutoff returns the retention cutoff: entries published before it
// are dropped. A zero time means "keep everything" (no retention).
// Entries without a publication date are always kept — their age is
// unknown, so deleting them would be a guess.
func (s *Syncer) cutoff(now time.Time) time.Time {
	if s.retention == nil {
		return time.Time{}
	}
	age := s.retention()
	if age <= 0 {
		return time.Time{}
	}
	return now.Add(-age)
}

// Sync fetches every feed once. A feed's fetch failure is recorded in
// the store and does not stop the run; only store failures and
// cancellation abort it (individually reported errors are joined).
func (s *Syncer) Sync(ctx context.Context) error {
	feeds, err := s.store.ListFeeds(ctx)
	if err != nil {
		return fmt.Errorf("fetch: list feeds: %w", err)
	}
	cutoff := s.cutoff(time.Now())
	var errs []error
	for _, f := range feeds {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.syncFeed(ctx, f, cutoff); err != nil {
			errs = append(errs, err)
		}
	}
	if !cutoff.IsZero() {
		if _, err := s.store.PruneEntries(ctx, cutoff); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// syncFeed refreshes one feed: remote content wins for metadata and
// entries, while read state stays untouched (store's job). Entries
// older than the cutoff are not stored in the first place, entries
// the title filter drops are not stored at all, undated ones are
// stamped with the pull time so they age out too, and without
// backfill only entries newer than the feed's watermark are stored —
// what the cache already has is never re-fetched as unread.
func (s *Syncer) syncFeed(ctx context.Context, f store.Feed, cutoff time.Time) error {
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
	// The newest real date decides both what counts as new and where
	// the watermark moves. Read it before undated entries get their
	// pull-time stamp, which must never advance the watermark: "now"
	// would hide genuine articles published earlier today. It counts
	// entries the filter drops as well: the watermark marks what the
	// feed has published, so clearing a filter later cannot flood the
	// list with the entries it hid.
	newest := newestPublished(parsed.Entries)
	entries := matchingFilter(parsed.Entries, f.Filter, f.FilterContent)
	if !s.loadOld() && !f.Watermark.IsZero() {
		entries = newerThanWatermark(entries, f.Watermark)
	}
	entries = dateUndated(withinRetention(entries, cutoff), at)
	if s.loadOld() && !f.Watermark.IsZero() {
		markBackfill(entries, f.Watermark)
	}
	if err := s.store.UpsertEntries(ctx, f.ID, entries); err != nil {
		return fmt.Errorf("fetch: upsert entries of feed %d: %w", f.ID, err)
	}
	if err := s.store.SetFeedResult(ctx, f.ID, at, ""); err != nil {
		return err
	}
	if newest.After(f.Watermark) {
		return s.store.SetFeedWatermark(ctx, f.ID, newest)
	}
	return nil
}

// matchingFilter applies the feed's include-only filter: keep an
// entry when its title contains the filter text, ignoring case —
// and, with filterContent set, when its tag-stripped content does.
// An empty filter keeps everything. This runs at store time, so it
// never deletes entries that are already in the database.
func matchingFilter(entries []store.Entry, filter string, filterContent bool) []store.Entry {
	if filter == "" {
		return entries
	}
	needle := strings.ToLower(filter)
	kept := make([]store.Entry, 0, len(entries))
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Title), needle) ||
			(filterContent && strings.Contains(strings.ToLower(stripHTML(e.ContentHTML)), needle)) {
			kept = append(kept, e)
		}
	}
	return kept
}

// stripHTML returns the text content of an HTML fragment. Matching
// the raw HTML would also match tag and attribute names, so a filter
// like "class" or "table" would hit every entry.
func stripHTML(s string) string {
	if s == "" {
		return ""
	}
	var b strings.Builder
	z := html.NewTokenizer(strings.NewReader(s))
	for {
		switch z.Next() {
		case html.TextToken:
			b.Write(z.Text())
		case html.ErrorToken:
			// io.EOF ends the loop; a malformed tail yields what
			// was read so far, which is all a match needs.
			return b.String()
		}
	}
}

// newerThanWatermark keeps entries published after the watermark and
// every undated entry: their age cannot be compared, and the store
// dedupes re-seen ones by guid. This is what stops a widened
// retention window from flooding the list with old unread entries.
func newerThanWatermark(entries []store.Entry, watermark time.Time) []store.Entry {
	kept := make([]store.Entry, 0, len(entries))
	for _, e := range entries {
		if e.PublishedAt.IsZero() || e.PublishedAt.After(watermark) {
			kept = append(kept, e)
		}
	}
	return kept
}

// markBackfill flags entries at or before the watermark as read:
// with backfill enabled they are history the reader has most likely
// seen, not new articles. Only applied to fresh inserts — the store
// never touches is_read on an existing row.
func markBackfill(entries []store.Entry, watermark time.Time) {
	for i := range entries {
		if !entries[i].PublishedAt.After(watermark) {
			entries[i].IsRead = true
		}
	}
}

// newestPublished returns the newest publication date in the batch.
// Undated entries do not count.
func newestPublished(entries []store.Entry) time.Time {
	var newest time.Time
	for _, e := range entries {
		if e.PublishedAt.After(newest) {
			newest = e.PublishedAt
		}
	}
	return newest
}

// withinRetention drops entries published before the cutoff. A zero
// cutoff keeps everything; undated entries are always kept.
func withinRetention(entries []store.Entry, cutoff time.Time) []store.Entry {
	if cutoff.IsZero() {
		return entries
	}
	kept := make([]store.Entry, 0, len(entries))
	for _, e := range entries {
		if e.PublishedAt.IsZero() || !e.PublishedAt.Before(cutoff) {
			kept = append(kept, e)
		}
	}
	return kept
}

// dateUndated stamps entries the feed gave no date for with the pull
// time, so retention can age them out like any other entry. It
// returns a new slice instead of mutating in place. The store keeps
// the first date it wrote, so re-syncing never moves the stamp.
func dateUndated(entries []store.Entry, at time.Time) []store.Entry {
	out := make([]store.Entry, len(entries))
	copy(out, entries)
	for i := range out {
		if out[i].PublishedAt.IsZero() {
			out[i].PublishedAt = at
		}
	}
	return out
}

// Schedule configures the background sync loop.
type Schedule struct {
	// Next returns the interval until the next sync. It is re-read
	// after every sync and whenever Wake signals, so settings
	// changes apply without restarting the app.
	Next func() time.Duration
	// Wake signals that the settings changed. It may be nil.
	Wake <-chan struct{}
	// OnSync, if non-nil, is called after every sync with its result.
	OnSync func(error)
}

// Run performs an initial sync and then repeats on the schedule,
// logging failures, until ctx is canceled.
func (s *Syncer) Run(ctx context.Context, sch Schedule) {
	report := func() {
		err := s.Sync(ctx)
		if err != nil {
			log.Printf("fetch: sync: %v", err)
		}
		if sch.OnSync != nil {
			sch.OnSync(err)
		}
	}
	report()
	timer := time.NewTimer(sch.Next())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			report()
			timer.Reset(sch.Next())
		case <-sch.Wake:
			// Settings changed: re-arm with the new interval.
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(sch.Next())
		}
	}
}
