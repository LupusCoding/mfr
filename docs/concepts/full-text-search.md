# Full-text search

Status: **draft** · Added: 2026-12-20

## Motivation

After a few months of syncing, the entry list holds thousands of
articles and the only way to find one is to remember which feed and
which week it arrived in. Users expect `/`-style search over what they
have collected.

## Proposal

A search box that filters the entry list by a text query, matching
article **titles and body text** across the selected feed or all
feeds. Results behave like the normal list: open, star, mark read all
work; clearing the query returns to the plain view.

## Design notes

- **Storage**: `entries` has `title` and `content_html`, but no plain
  text. Two candidate designs:
  1. **FTS5** — a virtual table over `title` + a stripped
     `content_text` column, kept in sync with triggers (or written in
     the same statement as the entry INSERT, since entries are
     insert-only). Fast, supports ranking and prefix queries.
  2. **LIKE** over `content_text` — no schema gymnastics, fine at the
     scale a personal reader reaches, but linear scans.
  Before choosing, verify FTS5 availability in `modernc.org/sqlite`
  (the pure-Go driver in use; check whether it is built with
  `SQLITE_ENABLE_FTS5` or a build tag). This is the first thing to
  test — it decides the design.
- **Layering**: search is a query, so it belongs in `store`
  (`EntryFilter` gains a `Query` field, or a dedicated
  `SearchEntries`), surfaced through the `listEntries` bridge method,
  rendered by the existing `renderEntries`. `fetch` and `api` stay
  untouched apart from the pass-through.
- **Plain text**: strip tags once, at store time, in `fetch` (where
  the content is already parsed) — cheaper than stripping on every
  query and keeps `content_html` for display.
- **Retention bounds search**: pruning deletes rows, so search only
  ever sees the keep window. That is consistent with the rest of the
  app; document it rather than working around it.
- Sanitization is unaffected: search reads stored text, it never
  renders it.

## Open questions

- **Scope of a query**: current feed only, or always all feeds? (The
  pane heading suggests: search within the selected feed, with an
  explicit "search everywhere" option — or simply always search all
  feeds and show the feed name per hit, like the *All feeds* view.)
- **UI placement**: persistent box above the entry list, or a `/`
  shortcut that reveals it? (Shortcuts are documented in the manual;
  `/` conflicts with nothing today.)
- **Ranking**: plain substring order (as stored) vs FTS5 relevance.
- **Minimum query length / debounce** to keep typing responsive.
- Diacritics and case folding beyond `strings.ToLower` — probably
  defer; `unicode` handling for CJK queries needs a decision too
  (substring matching works for CJK, token-based FTS does not).

## Out of scope

- Search operators (feed:, before:, is:unread) — a query language is
  a separate concept.
- Searching OPML or settings.
