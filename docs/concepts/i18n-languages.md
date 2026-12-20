# Multiple languages

Status: **approved (infrastructure only)** · Added: 2026-12-20 ·
Milestone: 15

## Motivation

The UI is English-only (v1 decision in plan.md). The likely audience
includes German, Spanish, Chinese, Japanese, Swedish and Finnish
speakers, and the maintainers' own users read at least German. A
reader in their own language is the difference between a tool they
use and a tool they try.

## Proposal (decided)

Build the translation **infrastructure** now, without shipping a
second language: a file layout, delivery mechanism, language
resolution and a parity test, so the first contributed language is a
pull request that only adds a file — no code changes.

## Design notes

- **Current state**: all strings live in `web/i18n.js` as one
  `MESSAGES.en` dictionary; `t()` already falls back to English and
  `applyTranslations()` fills every `data-i18n` attribute. The
  mechanism is language-ready; only `LANG` is hardwired to `'en'`.
- **Delivery — one JS file per language, inlined**: the window loads
  the page with a **null base URL** (opaque origin), so relative
  references cannot resolve — `web/embed.go` inlines `style.css`,
  `i18n.js` and `app.js` into the document for exactly this reason.
  Locale files therefore follow the same path: `web/locales/<lang>.js`
  defining `MESSAGES.<lang>`, listed in `index.html` and inlined by
  the existing `inlines` mechanism (plus the `//go:embed` pattern).
  All languages ship in the binary — a few KB each, irrelevant size —
  and no Go logic runs beyond the embed.
- **Language resolution**: `navigator.language` picks the best
  matching locale, overridable by a `language` key in `config.json`
  (same pattern as `theme`: bridge → settings, no localStorage).
  With only `en` present both paths resolve to English — the code
  path exists and is exercised before any translation lands.
- **Settings UI**: the language picker in Settings arrives **with the
  first real language**, not with the infrastructure (a picker with
  one entry is noise).
- **Quality gate**: a Go test reads the embedded locale files and
  asserts key parity against `en` — no missing keys, no stale extras.
  This is what makes machine-translated contributions safe to accept.
- Dates follow `Intl.DateTimeFormat` with the webview locale for now;
  aligning dates with the chosen UI language is a later refinement.
- Feed contents are never translated (plan.md).

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| JSON vs JS locale files, runtime load vs embed | JS files, inlined by `embed.go` (runtime `fetch`/relative tags are impossible under the null base URL) |
| Who picks the locale | `navigator.language`, overridden by `language` in `config.json` |
| Scope of milestone 15 | Infrastructure only — no second language yet; the settings picker comes with the first language |
| Translation workflow | Defined when the first language is contributed; the parity test is the gate |
| RTL layouts | Not needed for the planned locales; revisit if that changes |

## Out of scope

- Translating feed contents (plan.md: never).
- The language picker in Settings (arrives with the first language).
- Per-feed or per-entry language overrides.
