# Content-aware feed filter

Status: **approved** · Added: 2026-12-20 · Milestone: 17

## Motivation

The title filter (milestone 9) is include-only on the entry *title*.
Some feeds publish collections where the interesting term never
reaches the title: CISA's [advisories/alerts
feed](https://www.cisa.gov/cybersecurity-advisories/alerts.xml)
groups many CVEs into one alert, so a `grafana` filter never matches
an entry whose body is full of Grafana advisories. As a
cybersecurity engineer filtering a company's tech stack, the title
alone is not where the signal is.

## Proposal (decided)

- The Add/Edit feed dialog gets a checkbox under the title filter:
  **also match content**. The filter field itself is unchanged.
- **Default off** = today's title-only semantics; existing feeds and
  feeds with an empty filter behave exactly as before.
- With the checkbox on, an entry is stored when **its title *or* its
  content** contains the filter text (case-insensitive substring).
  Empty filter still keeps everything regardless of the checkbox.
- The checkbox is greyed out while the filter field is empty (nothing
  to match against).
- **A settings checkbox decides the default state of the content
  filter for new feeds**: `filterContentByDefault` in
  `config.json` (default **false**), shown in the settings dialog.
  The feed dialog pre-checks the box in *add* mode when the setting
  is on; *edit* mode always shows the stored per-feed flag.
- **Migration is deliberately inert**: every feed that exists when
  this ships keeps `filter_content = 0` (the column default) — the
  setting only affects feeds created afterwards, and users enable
  the content filter per feed by hand.

## Design notes

- **What "content" means**: the entry's stored content (feed
  `content:encoded`/`content`, falling back to `summary` — what
  `contentOf` already picks), **with HTML tags stripped**. Stripping
  uses `golang.org/x/net/html`, already in the module graph via
  bluemonday — promoting it to a direct dependency, not adding one.
  - Rejected: matching the raw HTML. It would also match tag and
    attribute names, so filters like `class`, `data` or `table`
    would match every entry — worse than losing an href-only mention
    (link text almost always repeats the term anyway).
- **Where**: still at **store time**, in `matchingFilter`
  (`internal/fetch/sync.go`), which runs right after
  `newestPublished`. The watermark decision stays pre-filter —
  dropped entries (title *and* content) continue to advance it, so
  clearing or widening a filter later cannot flood the list
  (existing decision, unchanged). Existing stored rows are never
  re-filtered — same rule as changing the title filter today.
- **Schema**: `feeds.filter_content INTEGER NOT NULL DEFAULT 0`
  (0 = title only). Additive column, but the uniqueness constraint
  must grow with it: `(url, name, "filter", filter_content)` — the
  content flag is a subscription setting, so two subscriptions may
  differ only by it, exactly as they may differ by name or filter.
  SQLite cannot ALTER a constraint, so the gate is the existing
  `rebuildFeeds` path: **missing `filter_content` column → rebuild**
  to the final shape (which, after milestone 14, also carries
  `folder_id` — the rebuild copies every column, so 14 must land
  before 17, which the milestone order already guarantees).
- **Bridge**: `addFeed` and `updateFeed` gain a trailing
  `filterContent` argument, strict like the existing ones (a
  missing argument is an error). Folders landed first, so it
  arrives after `folderID`: `addFeed(url, name, filter, folderID,
  filterContent)`, `updateFeed(id, name, filter, folderID,
  filterContent)`; `feedJSON` carries `filterContent`.
- **Settings**: `config.json` gains `filterContentByDefault`
  (boolean, default false — `config` package: field, default,
  parse/report like `loadOldEntries`); the settings dialog gets a
  checkbox (`settings.filterContentDefault`) with a note that
  existing feeds are unaffected. OPML-imported feeds are created
  with flag 0 and an empty filter, so the setting is irrelevant to
  them in practice.
- **Web**: checkbox in `#feed-form` (`feeds.filterContent`), wired
  through `saveFeedModal`; the field note (`feeds.filterNote`) is
  updated to mention content when checked.
- **Tests**: `matchingFilter` table grows content cases (title match,
  content match with tags around the term, neither, empty filter,
  flag off → content ignored); store round-trip + uniqueness with the
  flag; api arg-mapping tests for both dispatch cases; watermark test
  confirms dropped-by-content entries still advance it.
- **i18n**: `feeds.filterContent`, updated `feeds.filterNote`.

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| Default (per feed) | Checkbox off — title-only, current behavior |
| Default for new feeds | Settings checkbox `filterContentByDefault` (config.json, default false) pre-checks the feed dialog's add mode only |
| Migration | Existing feeds stay disabled (`filter_content = 0`); enabling is a manual per-feed act |
| Match semantics | Include-only, case-insensitive substring, title **or** content when enabled |
| Content basis | Tag-stripped text of the stored feed content (`x/net/html`), not raw HTML |
| Existing rows | Never re-filtered (consistent with today's filter) |
| Watermark | Unchanged: pre-filter, dropped entries still advance it |
| Uniqueness | Triple grows to `(url, name, filter, filter_content)` via `rebuildFeeds` |
| Readability (future) | Filter evaluates the feed stub at store time; a later full-text load is never re-filtered |
| Empty filter | Keeps everything; checkbox greyed out |

## Out of scope

- Regex/glob matching or per-term (OR/AND) expressions — plain
  substring only, like the title filter.
- Re-filtering already-stored entries when the setting changes.
- Filtering on author, link or any field other than title/content.
