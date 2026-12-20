# Multiple languages

Status: **draft** · Added: 2026-12-20

## Motivation

The UI is English-only (v1 decision in plan.md). The likely audience
includes German, Spanish, Chinese, Japanese, Swedish and Finnish
speakers, and the maintainers' own users read at least German. A
reader in their own language is the difference between a tool they
use and a tool they try.

## Proposal

The interface — never feed contents — can be displayed in a chosen
language, with English as the fallback for any missing string.

## Design notes

- **Current state**: all strings live in `web/i18n.js` as one
  `MESSAGES.en` dictionary; `t()` already falls back to English and
  `applyTranslations()` fills every `data-i18n` attribute. The
  mechanism is language-ready; only `LANG` is hardwired to `'en'`.
- **Why not JSON files loaded at runtime**: the window loads the page
  with a **null base URL** (opaque origin), so relative references
  cannot resolve — `web/embed.go` inlines `style.css`, `i18n.js` and
  `app.js` into the document for exactly this reason, and `fetch()`
  of `locales/de.json` would fail the same way. Whatever the format,
  the bytes must be embedded and delivered inside the page.
- **Candidate designs**:
  1. **One JS file per language**, `web/locales/de.js` defining
     `MESSAGES.de`, listed in `index.html` and inlined by the
     existing `inlines` mechanism in `web/embed.go`. No Go logic
     beyond the embed; all languages ship in the binary (a few KB
     each — irrelevant size); `LANG` picks at runtime.
  2. **Go picks the language**: a `language` key in `config.json`,
     `web.Page()` inlines only that locale. Smaller page, but the
     language now crosses the bridge and a restart is needed to
     change it.
  3. Keep everything in `i18n.js` — simplest until the file becomes
     unreviewable; fine for one extra language, poor for six.
- **Language selection**: `navigator.language` (system locale,
  automatic, no settings UI) vs an explicit picker in Settings
  persisted in `config.json` (consistent with `theme`). Automatic
  detection with an override is the usual answer.
- **Dates and numbers**: `Intl.DateTimeFormat` follows the webview
  locale, which may not match the chosen UI language — pick one
  source of truth.
- **Quality gate**: a Go test can read the embedded locale files and
  assert key parity against `en` (no missing keys, no stale extras) —
  cheap CI protection for a contribution-driven workflow.

## Open questions

- Design 1 vs 2 (or 1 + a `language` setting that only sets `LANG`
  from `config.json` via the bridge — no re-inline needed if all
  locales are in the page).
- First language to land, and who reviews it? (Machine translation
  without review is worse than English for most readers.)
- Translation workflow: PRs against `web/locales/*.js` with the
  parity test as the gate — do we accept machine-translated drafts
  flagged as such?
- Does `navigator.language` reflect the *webview* locale reliably on
  all three platforms?
- RTL layouts — none of the likely locales need it, but say so
  explicitly so it is a decision, not an oversight.

## Out of scope

- Translating feed contents (plan.md: never).
- Per-feed or per-entry language overrides.
