# Version hint

Status: **approved** · Added: 2026-12-20 · Milestone: 19

## Motivation

Nothing in the UI shows which build is running. When reporting a bug
or comparing behavior with the docs, a user needs the version —
today it only exists in git tags and the binary name.

## Proposal (decided)

- A **footer bar** spans the bottom of the layout (below sidebar,
  entry list and reader, full width).
- The **current build version is displayed at the right side** of
  the footer. The left side stays empty for now.
- The version string is shown verbatim (`v1.0.0`, or `dev` for an
  unversioned development build) — it is not translated.

## Design notes

- **Where the version comes from**: a package-level
  `version.Version` defaulting to `"dev"`, overridden at build time
  via `-ldflags "-X github.com/lupuscoding/mfr/internal/version.Version=…"`.
  The Makefile's `build-*` targets inject it from
  `git describe --tags --always`, so every tagged build prints its
  tag and a dirty/untagged build prints the commit. Nothing else
  (no `runtime/debug` build info — it cannot yield the tag).
- **Bridge**: a `getVersion` dispatch case returning the string.
  The value is wired in `cmd/mfr` and handed to `api.New` (one more
  parameter — construction-time injection, so tests can pass their
  own value without touching globals).
- **Web**: the footer element lives in `index.html`; `app.js` calls
  `getVersion()` once at startup and fills the right side. CSS adds
  the footer row to the existing layout grid (fixed height, subtle
  background, right-aligned content) with the theme's custom
  properties.
- **Tests**: api test for the `getVersion` dispatch (injected value
  round-trips; nil/empty case returns `dev`-style fallback). Store
  and fetch untouched.
- **i18n**: no new translatable strings (a bare version number);
  if an aria-label is added, it goes through `t()`.

## Decisions (2026-12-20)

| Question | Decision |
|---|---|
| Location | Footer bar across the bottom of the layout |
| Alignment | Version at the right; left side empty |
| Source | `version.Version` ldflags var, default `dev`, Makefile injects `git describe --tags --always` |
| Delivery to UI | `getVersion` bridge method, called once at startup |
| Formatting | Verbatim, not translated (`v1.0.0` / `dev`) |

## Out of scope

- **Build numbers** (a counter for official builds only, never for
  user builds) — explicitly **deferred** by the user on 2026-12-20;
  the open question was how to mark a build as "official". Revisit
  together with a release-process decision.
- Update checks or "new version available" notices — see
  [check-for-updates.md](check-for-updates.md) (the "new features"
  dialog covers post-update onboarding).
- A copy-to-clipboard or click-to-copy version.
- Showing the version anywhere but the footer.
