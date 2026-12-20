# App tour

Status: **approved** · Added: 2026-12-20 · Milestone: 18

## Motivation

MFR has no onboarding: a first-time user faces three panes and a
handful of buttons with nothing pointing at them. A short,
highlighted tour teaches the layout, the core actions and where
settings live — and doubles as the place future features can point
users at ("there's a new step for that").

## Proposal (decided)

- **First run**: a dialog offers the tour with two buttons — *Start
  tour* / *Dismiss*. The flag lives in `config.json` (never
  localStorage — opaque origin); it is set when the dialog is
  dismissed **or** the tour finishes, so the offer appears exactly
  once.
- The tour can be started again from a **button in the settings
  dialog**.
- Each step **highlights the relevant UI part** (spotlight over the
  element) and shows a short description; the step box has
  Next/Back/Skip, `Esc` closes it like any dialog.

### Steps (stable ids)

| # | id | Covers |
|---|---|---|
| 1 | `layout` | The three panes and header buttons; sidebar details — unread badge, error underline (hover for the error), display-name fallback; the **All feeds** view |
| 2 | `add-feed` | The add/edit dialog end to end: **URL, display name, title filter**; offers to add the example feed; `Esc` closes dialogs |
| 3 | `navigation` | Moving through the list: `j`/`k` move, open and mark read; clicking entries |
| 4 | `reader-actions` | Reader toolbar buttons — star (`s`), mark unread/read (`m`) — **and sync**: ↻ button, background sync, *Last synced* indicator, sync toast (`r`) |
| 5 | `open-in-browser` | ↗ opens the original in the browser; in-article links open externally too |
| 6 | `remove-feed` | ✕ removes a feed with its entries — done on the **example feed** |
| 7 | `settings` | ⚙ dialog: sync interval, retention, load-old-entries; the theme button (header) is pointed out here too |
| 8 | `opml` | Import/export OPML, the two buttons inside the settings dialog |

**Extensibility** (required): steps carry stable ids and are
inserted *relative to ids* — `after: 'reader-actions'`,
`before: 'remove-feed'`, or append as the new last step — never by
hardcoded position. So "mark a whole feed as read" slots in between
existing steps and an unrelated future feature can become the last
step, without renumbering anything. A step whose target element is
missing at runtime is skipped (defensive, not expected).

**Shortcuts are mentioned inline** in the step that explains the
functionality (`j`/`k` in navigation, `m`/`s`/`r` in reader-actions,
`Esc` where dialogs appear) — no standalone shortcuts step.

## Design notes

- **Example feed is synthetic**: an embedded fixture of **3–5 fake
  posts**, parsed in Go through the same `gofeed` pipeline as real
  feeds (no network, no external service that could drift or fail),
  inserted by a new `addExampleFeed` bridge method. Its URL uses a
  non-`http(s)` scheme, and the syncer gains a guard to **skip
  non-http(s) feeds** — otherwise every sync would record an error
  on it (underlined sidebar row). Dates are set relative to
  insertion time so retention never prunes it mid-tour.
- **Tour mechanics**: plain vanilla JS (AGENTS.md: no framework, no
  npm) — a positioned spotlight element plus a callout box, reusing
  the existing modal patterns and `t()` for every string.
- **State**: `config.json` gains `tourSeen` (bool, default false)
  through the settings bridge, same pattern as `theme`.
- **Layering**: step registry and rendering live in `web/`; the only
  Go surface is `addExampleFeed` (fixture parse + store insert) and
  the config key. Store/fetch otherwise untouched — apart from the
  non-http(s) skip guard in `fetch`.
- **Cleanup**: step 6 removes the example feed; if the user skipped
  that step, the feed simply stays (it is a working example), and a
  re-run re-adds it only if it is gone.

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| First-run offer | `config.json` flag, set on dismiss or completion; Settings re-opens the tour |
| Sync coverage | Merged into the reader-actions step — the buttons explained together |
| Shortcuts | Mentioned inline in the step that owns the feature; no dedicated step |
| Open-in-browser | Own step, after `reader-actions` |
| OPML | Own step, after `settings` |
| Step 2 scope | Full add/edit dialog: URL, display name, title filter |
| All feeds + list indicators | Mentioned in the `layout` step |
| Example feed | Embedded fake feed (3–5 posts), never a real URL |
| Step insertion | Stable ids + relative insertion (after/before/append); missing target → skip |

## Out of scope

- Hover coach-marks or a guided cursor — the tour is click-driven.
- Tour analytics or progress persistence beyond `tourSeen`.
- Translated tour content arrives with the language infrastructure
  (milestone 15) — strings go through `t()` from day one.
