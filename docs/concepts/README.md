# Feature concepts

One draft per feature considered for post-v1. A concept is a
proposal, not a commitment: it exists to make the trade-offs visible
before code is written.

## Format

Each file uses the same skeleton:

- **Status** — `draft` while questions are open; `approved` once it
  moves into plan.md as a milestone.
- **Motivation** — the user problem, in one or two paragraphs.
- **Proposal** — what the feature would do from the user's side.
- **Design notes** — how it would fit the current architecture
  (`store` / `fetch` / `api` / `web` layering, migrations, AGENTS.md
  constraints such as the short dependency list).
- **Open questions** — what must be decided before implementation.
- **Out of scope** — what this concept deliberately does not cover.

## Backlog

| Concept | File | Status |
|---|---|---|
| JSON Feed support | [json-feed.md](json-feed.md) | approved — milestone 13 |
| Folders | [folders.md](folders.md) | approved — milestone 14 |
| Multiple languages | [i18n-languages.md](i18n-languages.md) | approved (infrastructure only) — milestone 15 |
| Mark feed as read | [mark-feed-read.md](mark-feed-read.md) | approved — milestone 16 |
| Content-aware feed filter | [content-filter.md](content-filter.md) | approved — milestone 17 |
| Full-text search | [full-text-search.md](full-text-search.md) | draft — pending the FTS5 spike |
| Full-text fetch (readability) | [readability.md](readability.md) | draft |

Engineering tasks that are not features (Windows cross-build,
`web/mfr.d.ts` for the IDE) stay in plan.md's Deferred section.
