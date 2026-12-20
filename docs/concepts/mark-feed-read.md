# Mark feed as read

Status: **approved** · Added: 2026-12-20 · Milestone: 16

## Motivation

A feed that publishes a lot of items you don't care about (security
advisories on a slow day, a busy aggregator) leaves dozens of unread
rows. Reading or `m`-ing them one by one is exactly the busywork a
reader exists to avoid — and the unread badge stays red until you do
it.

## Proposal (decided)

- A button in the **entry list, at the top, next to the feed title**
  (the pane heading) marks **every entry of the currently opened
  feed** as read in one click.
- **Read-only direction**: the button only ever marks *as read*.
  There is no bulk "mark as unread" — per-entry `m` stays the way
  back.
- It acts **only on the opened feed**. In the *All feeds* view there
  is no single opened feed, so the button is hidden there — it never
  marks everything at once.
- One click, no confirmation dialog (the point is saving clicks);
  a failure surfaces through the existing toast pattern.

## Design notes

- **Store**: a dedicated `MarkFeedRead(ctx, feedID)` — one
  `UPDATE entries SET is_read = 1 WHERE feed_id = ? AND is_read = 0`.
  Reusing `MarkRead(ids)` would mean loading every entry id first;
  for a feed with thousands of rows that is exactly the waste this
  feature removes. Unknown feed id updates nothing and returns no
  error (idempotent, like re-marking an already-read entry).
- **Layering**: `store` owns the query; the `repository` interface in
  `api` gains `MarkFeedRead`; dispatch gets a `markFeedRead(id)`
  case (single-arg, like `removeFeed`); `fetch` is untouched — read
  state is store-only by design.
- **Web**: a `.btn` next to `#entries-heading`, hidden whenever
  `state.feedId === 0` (All feeds) and when the list is empty is a
  nicety, not a requirement. After the call, refresh feeds (badge
  drops to zero) and entries (rows flip to read) — the same refresh
  pair `toggleRead` uses. Failure → `toast.markFailed`.
- **i18n**: `entries.markFeedRead` ("Mark all as read") through
  `t()`; no hardcoded English.
- **No schema change**: read state already lives in `entries.is_read`.
- Starred entries are marked read like any other row — starring and
  read state are independent by design (m11), and starred entries
  stay exempt from pruning regardless.

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| Scope | The currently opened feed only — never "all feeds" |
| All feeds view | Button hidden (no single opened feed) |
| Direction | Read only; no bulk mark-unread |
| Placement | Entry-list pane heading, next to the feed title |
| Confirmation | None — one click, toast only on failure |
| Unknown feed id | No-op, no error |

## Out of scope

- Bulk mark-unread (per-entry `m` remains the only way back).
- Marking a folder or everything as read.
- Keyboard shortcut for the button.
