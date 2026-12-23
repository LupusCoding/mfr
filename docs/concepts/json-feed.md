# JSON Feed support

Status: **approved** · Added: 2026-12-20 · Milestone: 13

## Motivation

RSS and Atom cover most of the feed world, but JSON Feed
(https://jsonfeed.org) is used by a growing number of sites and some
feeds only offer it. Today a JSON Feed URL fails at parse time and the
sidebar shows the error.

## Proposal

Subscribing to a JSON Feed URL works exactly like RSS/Atom: same Add
feed dialog, same entries, no format the user has to care about.

## Design notes

- `gofeed` (already a dependency) parses JSON Feed — its `Parse`
  sniffs the document format, and `internal/fetch/client.go` feeds it
  the raw bytes (`gofeed.NewParser().Parse(bytes.NewReader(body))`),
  so no new dependency and likely no new code path beyond headers and
  fixtures.
- The work is therefore mostly **verification**: add
  `internal/fetch/testdata/*.json` fixtures and tests asserting the
  same stored shape as the RSS/Atom fixtures (title, site URL, entry
  GUIDs, dates, content).
- **Spike result (2026-12-20)**: a temporary test parsed a JSON Feed
  v1.1 document with `gofeed.NewParser().Parse` — title, item GUID,
  link and `date_published` all came through; `Author` is nil, which
  `authorOf` already tolerates. `convert()` needs no changes.
- Feed discovery (finding a feed from a site URL) is **not** part of
  this concept — users paste the feed URL directly today.

## Decisions (2026-12-20)

- **No `Accept` header change** — stay format-agnostic and let
  `gofeed` sniff the document, exactly as RSS/Atom work today.
  Revisit only if a real server refuses our requests.
- Fixtures + tests are the whole feature; no new dependency, no
  schema change, no UI change (the Add feed dialog is format-blind).

## Out of scope

- JSON Feed paging (`fetch_next_url`) — MFR stores what one document
  contains, like it does for RSS pages.
- HTML autodiscovery (`<link rel="alternate">`).
