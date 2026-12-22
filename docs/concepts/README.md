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
| App tour | [app-tour.md](app-tour.md) | approved — milestone 18 |
| Version hint | [version-hint.md](version-hint.md) | approved — milestone 19 |
| Feed alerts | [feed-alert.md](feed-alert.md) | approved — milestone 20 |
| Check for updates | [check-for-updates.md](check-for-updates.md) | draft — awaiting spec (incl. update process) |
| Full-text search | [full-text-search.md](full-text-search.md) | draft — pending the FTS5 spike |
| Full-text fetch (readability) | [readability.md](readability.md) | draft |

**Awaiting spec** (user will detail these one-by-one): "new
features" dialog since last update, support button (GitHub issues),
documentation button (project README), check for updates (including
the update process).

## Implementation priority

Milestone numbers in plan.md are **stable identifiers**: they record
when a concept was planned and never move — renumbering would churn
history and force a justification for what is only a priority
change. This list is the living build order; edit it freely as
priorities move, no ceremony needed.

**Version 1.1.0** (decided 2026-12-21):

1. **Folders** (milestone 14) ✅
2. **Mark feed as read** (16) ✅
3. **Content-aware filter** (17) ✅
4. **Full-text search** (draft) — blocked on the FTS5 spike; the
   spike comes first, then the concept is approved and numbered

**After 1.1.0** (order open):

5. **Multiple languages — infrastructure** (15)
6. **JSON Feed** (13)
7. **App tour** (18)
8. **Version hint** (19)
9. **Feed alerts** (20)

The only technical constraint, already satisfied by this order:
content-filter's uniqueness rebuild (`rebuildFeeds`) must copy
`folder_id`, so **Folders lands before Content-aware filter** — or
the rebuild is written to copy whatever columns exist. Everything
else is independent; the order here is preference, not correctness.

New concepts are appended here when approved; a concept can be
reordered, split or dropped without touching plan.md.

Engineering tasks that are not features (Windows cross-build,
`web/mfr.d.ts` for the IDE) stay in plan.md's Deferred section.
