# Full-text fetch (readability-style)

Status: **draft** · Added: 2026-12-20

## Motivation

Many feeds publish only a title and a summary, so the reader pane
shows a truncated article and the rest is one click (and one browser
window) away. The feed is the reason the entry exists; the article
page has the text.

## Proposal

For entries whose feed content is a stub, MFR fetches the article
page and stores the extracted main content, so the reader pane shows
the full article in place. A visible indicator (or a "load full text"
button) tells the user the content came from the article page rather
than the feed.

## Design notes

- **Dependency** (must be proposed per AGENTS.md before adding):
  a readability port such as `github.com/go-shiori/go-readability`.
  Evaluate size and license before committing; this is the only new
  dependency the feature implies.
- **Layering**: only `internal/fetch` may perform network I/O, so
  article fetching lives there — e.g. the syncer/fetcher interface
  gains `FetchArticle(ctx, url) (html string, err error)` and the
  bridge exposes it to the reader pane. `store` gains an UPDATE path
  for `content_html` (today entries are insert-only, which this
  concept deliberately changes for this one column).
- **Sanitization**: extracted HTML is untrusted feed-adjacent content
  and must pass through bluemonday before it is stored or rendered —
  same rule as feed content.
- **Caching**: store the result once; re-fetching on every open would
  hammer the site and slow the pane. Pruning removes it with the
  entry; a re-sync does not bring it back (entries are insert-only).
- **Politeness**: on-demand fetching (user opens the entry) is far
  gentler than prefetching every entry at sync time; add a per-domain
  delay and a size cap (mirror `maxFeedSize`).

## Open questions

- **Trigger**: automatic on open (transparent, but surprising network
  traffic and slower opens) vs an explicit button (predictable, one
  extra click). Recommend the explicit button for v1 of the feature.
- **Per-feed opt-in** vs global setting vs automatic-only-for-stubs —
  who decides, and where does the switch live (`feeds` column vs
  `config.json`)?
- **Which extraction library**, after a real look at maintenance,
  license and output quality on German/English article pages.
- **Failure behavior**: fall back to the feed content silently, or
  keep the button and show a toast (`toast.*` pattern already exists)?
- Interaction with the **watermark** — none expected (article fetch is
  not a sync), but confirm `last_fetched_at`/`last_error` are not
  clobbered by article-fetch failures.

## Out of scope

- Full-site fetching / readability for paywalled or login-only pages.
- Storing a second copy of the article (archives, offline reading).
- robots.txt negotiation policies — follow the site's own response.
