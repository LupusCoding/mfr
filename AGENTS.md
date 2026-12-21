# AGENTS.md — MFR (Minimalistic Feed Reader)

## Project overview

MFR is a single-binary desktop feed reader. It opens a native window
(webview) with an embedded HTML/CSS/JS UI. There is **no server** and
**no frontend build step**: the UI is plain static files embedded via
`//go:embed`. Read state lives in a local SQLite file.

Module path: `github.com/lupuscoding/mfr`

## Architecture

    cmd/mfr/         entry point: open DB, start scheduler, open window
    internal/store/  SQLite schema + queries (feeds, entries, read state)
    internal/fetch/  fetch + parse feeds (gofeed), periodic sync scheduler
    internal/api/    JS↔Go bridge: methods bound into the webview
    internal/opml/   OPML import/export
    web/             index.html, app.js, style.css (embedded, never served)

Data flow:  web UI → window.mfr.* (bridge) → api → store/fetch → SQLite

Key rules:
- Only `internal/api` talks to the webview; only `internal/store` talks
  to SQL; only `internal/fetch` performs network I/O.
- `api` depends on store/fetch through interfaces defined by the
  consumer (in `api`), so the bridge is testable without a DB or network.
- Feed HTML is untrusted: it must pass through bluemonday before it
  reaches the DOM.

## Coding guidelines

SOLID and clean code are prerequisites, not aspirations.

### SOLID
- **S** — One responsibility per package and per function. If a
  function needs a comment to explain its phases, split it.
- **O** — Extend behavior through interfaces and new types, not by
  editing working code (e.g., new sync strategies implement the existing
  fetcher contract).
- **L** — Implementations must be substitutable: never panic or
  no-op on a method of an interface you claim to implement.
- **I** — Small, consumer-defined interfaces ("accept interfaces,
  return structs"). Prefer `interface { Get(id) (*Entry, error) }`
  defined where it's used over one big package-level interface.
- **D** — Depend on abstractions at layer boundaries: `api` →
  `store.Repository`, `fetch` → `store` interfaces, never on concrete
  SQLite/webview types outside their own package.

### Git & commits
- Use **Conventional Commits**: `type(scope)!: summary`, with types
  `feat`, `fix`, `docs`, `refactor`, `test`, `build`, `ci`, `perf`,
  `style`, `chore`.
- Summary line: lowercase, imperative mood ("add", not "added"), no
  trailing period, ≤ 72 characters.
- Explain **why** in the body when it isn't obvious; wrap at 72 chars.
- Keep commits atomic: one concern per commit, never mix unrelated
  changes.
- Mark breaking changes with `!` after the scope and a
  `BREAKING CHANGE:` footer.

### Branch workflow

- `main` holds releases (version tags, e.g. `v1.0.0`).
- `develop` is the integration branch: docs, specs, concepts and
  test runs live here, and the user merges finished features into it.
- Every feature is implemented on its own branch cut from `develop`:
  `feature/<kebab-case>` — e.g. `feature/json-feed`,
  `feature/folders`.
- A `feature/*` branch always belongs to exactly one approved
  feature concept (`docs/concepts/`): one concept, one branch.
- **Where a bug gets fixed**:
  - found while a `feature/*` is in progress → on **that feature
    branch** (the default; never a side branch);
  - found on `develop` or `main` → `bugfix/<kebab-case>` cut from
    `develop`;
  - the keyword **hotfix** in the user's request →
    `hotfix/<kebab-case>` cut from `main` instead of `develop`;
  - the user may explicitly request a `bugfix/*` for a
    feature-branch bug — a per-bugfix decision; without that
    instruction the defaults above apply.
- **Agents never merge** into `develop` or `main` — no
  `git merge`, no fast-forwards, no rebases onto them. Merging is
  the user's job; an agent finishes a feature by reporting that its
  `feature/*` branch is ready to merge.
- Agents may commit **docs, specs and concepts** directly on
  `develop`, and run the quality gates on any branch, but all
  feature code stays on its `feature/*` branch until the user
  merges it.

### Clean code
- Follow standard Go: `gofmt`, `go vet` clean; idiomatic naming;
  no unused code — delete it, git keeps history.
- Errors: wrap with `fmt.Errorf("...: %w", err)` for context; never
  ignore a returned error; no `panic` outside `main` for unrecoverable
  startup failures.
- Small, flat packages; no import cycles; keep `internal/` internal.
- Comments explain **why**, not what; exported identifiers get godoc.
- No premature abstraction, no speculative generality (YAGNI) — this
  tool is deliberately minimalistic.
- Keep the dependency list short; propose new deps before adding them.
- Use `context.Context` for cancellation (sync scheduler, fetches).
- UI: vanilla JS, no framework, no npm. Keep `web/` files small and
  readable. All user-visible strings go through `t()` in `web/i18n.js` —
  never hardcode English in HTML/JS (feed content is never translated).
  Theming uses CSS custom properties with a `data-theme` override on
  top of `prefers-color-scheme`.

## Testing guidelines

### Target
- **≥ 70% statement coverage** across `./internal/...`.
- Excluded from the target: `cmd/` (wiring only) and webview glue
  code that cannot run without a GUI. If excluded code grows, say so
  in the PR rather than padding coverage.

### Only valuable tests
A test earns its place if it would **catch a real regression or
document an expected behavior**. Concretely:

**Test:**
- `store`: CRUD, uniqueness constraints, unread-count queries,
  read/unread transitions — against a real temp-file/in-memory SQLite.
- `fetch`: parsing of RSS/Atom fixtures (`testdata/*.xml`) into the
  expected stored shape; error handling for malformed feeds; HTTP
  failures via `httptest.Server`.
- `api`: each bridge method against a fake in-memory repository —
  argument mapping, JSON shape, error propagation to the UI.
- `opml`: import → export round-trip and edge cases (empty file,
  unknown elements).

**Do not test:**
- Trivial getters/setters, struct literals, or code that only
  delegates without logic.
- Third-party library behavior (gofeed, bluemonday, sqlite drivers).
- HTML/CSS/JS in `web/` — manual verification; UI glue in `main`.
- Implementation details (private helper call sequences) — test
  behavior through the package's public surface so refactors don't
  break tests.

### Test style
- `github.com/stretchr/testify` (`require`/`assert`) is the preferred
  assertion library; standard `testing` + `httptest` for fixtures and
  servers. New test deps still need a reason.
- Table-driven tests for anything with multiple cases; subtests via
  `t.Run`.
- Names read as specifications: `TestMarkRead_AlreadyRead_NoChange`,
  `TestParseFeed_MissingGuid_FallsBackToLink`.
- Deterministic and fast: no real network, no `time.Sleep`, no
  reliance on wall-clock time (inject a clock if needed), no shared
  global state; each test creates its own temp DB.
- Tests fail loudly: always assert; never ignore returned errors.

### Running
    go vet ./...
    go test ./... -coverprofile=cover.out
    go tool cover -func=cover.out | tail -1   # total coverage
