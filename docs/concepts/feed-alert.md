# Feed alerts

Status: **approved** · Added: 2026-12-21 · Milestone: 20

## Motivation

Some feeds are time-critical (CISA advisories, incident notices):
the user wants to *notice* when they publish, not discover it on the
next visit. A per-feed opt-in alert reports new posts after each
automatic sync — without nagging on manual syncs and without one
popup per feed.

## Proposal (decided)

- **Per-feed checkbox "alert on new posts"** in the add/edit feed
  dialog, next to the content-filter checkbox. **Default off**;
  existing feeds stay off (inert migration, same rule as
  `filter_content`).
- **After an auto-sync** (scheduler `Run` loop — including the
  startup sync, **not** the manual ↻ `syncNow` path), if any
  alerting feed stored new posts, **exactly one message** is
  triggered containing **one line per alerting feed with its new-post
  count**. Feeds without alerting, and feeds with zero new posts,
  are never listed. No new posts in alerting feeds → no message.
- **Delivery**: the in-app toast is **unchanged** — it keeps
  showing only "Sync complete" (and the failure toast on error),
  never a list or counts. The alert message (one line per feed with
  its count) is delivered **exclusively as a native OS
  notification, and only while the window is unfocused** — when the
  app is in front, the new posts are visible in the list anyway.
  Focused → no alert message at all; unfocused → native
  notification. Never both, never in-app.

## Design notes

- **"New post" = a row the store actually inserted**, i.e. a guid it
  did not have before, **and** stored unread — so title-filter drops,
  watermark skips, retention drops and backfill rows (inserted
  already-read history) never count. The count is per feed for that
  one sync run.
- **Counting**: `UpsertEntries` gains a return value — the number of
  newly inserted rows. SQLite's `changes()` cannot be trusted here:
  the statement is an `ON CONFLICT DO UPDATE` upsert that counts
  updates as changes too, so the store pre-checks which guids are
  new inside the existing transaction (exact SQL at implementation).
- **Auto vs manual is structural**: `Sync` returns a report
  (`map[feedID]newPosts`) alongside its error, and only
  `Schedule.OnSync` — which the scheduler calls and `syncNow` never
  touches — carries it into `NotifySyncDone`. The `sync-done` event
  payload gains an `alerts` array (`[{name, count}]`, only feeds
  with `alert = 1` and count > 0, in `ListFeeds` order); manual
  syncs send the event without it. Posts fetched by a manual sync
  are therefore never alerted — the watermark has already moved
  (accepted, that is what "not after manual sync" means).
- **Focus decision lives in JS**: on a `sync-done` event with
  alerts, `app.js` checks `document.hasFocus()` — focused: do
  nothing extra (the existing "Sync complete" toast fires exactly as
  today); unfocused: call the new bridge method
  **`notifyNative(title, body)`**. The JS builds both strings from
  `t()` keys, so Go carries no translatable text. `api.New` gains an
  injected `notifyNative func(title, body string) error` (nil-safe,
  same pattern as `openExternal`); `cmd/mfr` wires the platform
  implementation.
- **No alert content ever reaches the in-app toast**: the toast
  pipeline (`toast()`, `sync.done`, `sync.failed`) is untouched. On
  a sync **error** the alert is dropped for that run — the failure
  toast is in-app only, unchanged — and the next auto-sync reports
  its own.
- **Schema**: `feeds.alert INTEGER NOT NULL DEFAULT 0` — a plain
  additive `ALTER TABLE ADD COLUMN`, **no `rebuildFeeds` and no
  uniqueness change**: unlike `filter_content`, alerting does not
  affect which entries are stored, so it is a notification
  preference, not part of the subscription's identity.
- **Native notifications need a new dependency**: proposed
  `gen2brain/beeep` (no cgo; notify-send/DBus on Linux, AppleScript
  on macOS, PowerShell on Windows — macOS verified when the machine
  arrives). It is wired only in `cmd/mfr` (excluded from coverage);
  the api layer tests `notifyNative` through a fake.
- **Known behavior**: the first auto-sync after enabling alerting on
  a freshly added feed reports that feed's whole initial batch — it
  genuinely is unread new content. No special-casing.

## Decisions (2026-12-21)

| Question | Decision |
|---|---|
| Activation | Per-feed checkbox in the add/edit dialog, default off; existing feeds stay off |
| Trigger | Auto-syncs only (scheduler `Run`, incl. startup); manual ↻ never alerts |
| Granularity | Exactly one message per sync, one line per feed with its count |
| Which feeds | `alert = 1` and at least one new post this run; others never listed |
| Counted posts | Newly inserted guids stored unread — no filter/watermark/backfill rows |
| Delivery | Native OS notification only, and only while unfocused; focused → no alert message |
| In-app toast | Unchanged — always only "Sync complete"/failure, never alert content |
| Message priority | Sync error → failure toast as today, alert dropped that run |
| Schema | Additive `alert` column; no uniqueness/rebuild (notification preference, not identity) |
| Dependency | `gen2brain/beeep` (proposed with this concept) via injected func, wired in `cmd/mfr` |

## Out of scope

- Per-entry or per-category alerting rules, keywords, or sounds.
- Alerting on fetch *errors* (the sidebar error underline covers
  that).
- Notifying while the app is closed — the scheduler only runs with
  the app.
- Snoozing, digest scheduling, or quiet hours.
