# Full-text search

Status: **approved** · Added: 2026-12-20 · Milestone: 21

## Motivation

After a few months of syncing, the entry list holds thousands of
articles and the only way to find one is to remember which feed and
which week it arrived in. Users expect `/`-style search over what they
have collected.

## Proposal (decided)

- A **persistent, slim search box at the top of the entry list**
  filters the visible entries by a text query, matching article
  **titles and body text**. Pressing `/` moves focus into it (the
  manual documents shortcuts; `/` conflicts with nothing today);
  `Esc` clears the query and blurs the box.
- **Scope is the current view**: in a feed, the query searches that
  feed; in *All feeds*, it searches everything. No separate "search
  everywhere" mode — the other list filters already work this way.
- Results behave like the normal list: open, star, mark read all
  work; clearing the query returns to the plain view.
- **Matching**: FTS5, one whitespace-separated term per word, each
  term quoted with a prefix wildcard (`php` → `"php"*`), terms
  ANDed. Case-insensitive; diacritics folded (`Ubertragung` matches
  `Übertragung` — unicode61's default). Every term is quoted, so
  punctuation and FTS operators in user input are literal: a
  punctuation-only query matches nothing instead of erroring.
- **Order**: results keep the list's normal newest-first order —
  no relevance (bm25) reordering.
- **Minimum query length 2 characters**, 150 ms debounce; shorter
  input shows the plain list.

## Design notes

- **Spike (2026-12-22, decides the design)**: `modernc.org/sqlite`
  v1.64.0 bundles SQLite 3.54.1 compiled with `ENABLE_FTS5` — FTS5
  is available with no build tag or new dependency. Verified in a
  standalone probe: create/insert/match, phrase-prefix queries,
  `RETURNING id` through prepared statements, index refresh via
  delete+insert, diacritics folding, and — critical — an
  `AFTER DELETE` trigger **does fire on `ON DELETE CASCADE`** (with
  mfr's `PRAGMA foreign_keys = ON`), so prune and feed/folder
  deletes keep the index in sync. The rejected alternative was the
  `trigram` tokenizer (true substring, CJK) because its queries need
  ≥3 characters: a 2-char query like `go` or `ai` can never match —
  the probe confirmed 0 hits. LIKE was rejected as the unindexed
  scan it is; at this scale FTS5 costs no more.
- **Storage**: a contentful standalone FTS5 table
  `entries_fts(title, body)` whose **rowid is `entries.id`** — no
  new column on `entries`, no copy of `content_html` semantics to
  keep aligned; the table stores its own text copy (fine within the
  retention window).
- **Write path (Go, same transaction)**: `UpsertEntries` gains
  `RETURNING id` on the existing upsert and writes the index row
  (delete + insert) beside it — re-syncs that correct a title or
  the content refresh the index row too.
- **Delete path (SQL)**: one `AFTER DELETE ON entries` trigger
  deletes the matching `entries_fts` row. One statement covers every
  delete path — retention prune, feed delete, folder cascade —
  instead of Go code at each site; without it, pruned entries would
  leave dead index rows behind forever (`entries.id` is
  AUTOINCREMENT, so stale rowids never match anything again, but
  they would accumulate with every retention pass).
- **Plain text**: `store.StripHTML` is the single definition of an
  entry's plain text (x/net/html, already a direct dependency). It
  replaces `fetch`'s private `stripHTML` — the content filter and
  the search index strip the *same* `content_html` string, so
  "matches the content filter" and "found by search" stay in step.
  `store` owns it because the backfill migration (below) needs the
  same transformation and `store` may not import `fetch`.
- **Migration**: `Open` creates table + trigger if missing, then
  backfills index rows missing from `entries_fts` (count-gated, then
  `NOT EXISTS` — idempotent, resumes an interrupted backfill). The
  backfill strips stored `content_html` with `store.StripHTML`.
- **Retention bounds search**: pruning deletes rows, the trigger
  deletes index rows — search only ever sees the keep window. That
  is consistent with the rest of the app; documented, not worked
  around.
- **Layering**: search is a query, so it lives in `store`
  (`EntryFilter.Query` builds an `IN (SELECT rowid FROM entries_fts
  WHERE entries_fts MATCH ?)` condition ANDed with the existing
  filter, preserving the list order). `api` passes the query through
  the existing `listEntries` **object** argument (one new JSON
  field — no positional-arg change); `web` debounces input and
  renders through the existing `renderEntries`. `fetch` changes only
  where it called its own strip helper.
- **CJK and beyond**: unicode61 treats a run of Han characters as
  one token, so a CJK query matches a whole run but not a substring
  of it. Deferred (as were diacritics, which turned out to fold for
  free) — revisit with a tokenizer decision if a translation ever
  needs it.
- Sanitization is unaffected: search reads stored text, it never
  renders it.

## Out of scope

- Search operators (feed:, before:, is:unread) — a query language is
  a separate concept.
- Relevance ranking and highlight-in-list.
- Searching OPML or settings.
