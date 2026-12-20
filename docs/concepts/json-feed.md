# JSON Feed support

Status: **draft** · Added: 2026-12-20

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
- Check whether the `Accept` request header should advertise
  `application/feed+json` — some servers content-negotiate.
- `maxFeedSize`, timeout, user agent and the watermark/filter pipeline
  apply unchanged; conversion already goes through `convert()`.

## Open questions

- Does `gofeed` v1.7.0 handle JSON Feed's `authors`/`language`
  fields the way we want, or does `convert()` need small additions?
- Should the fetcher send an `Accept` header listing the three
  formats, or stay format-agnostic?
- Feed discovery (finding a feed from a site URL) is **not** part of
  this concept — users paste the feed URL directly today.

## Out of scope

- JSON Feed paging (`fetch_next_url`) — MFR stores what one document
  contains, like it does for RSS pages.
- HTML autodiscovery (`<link rel="alternate">`).
