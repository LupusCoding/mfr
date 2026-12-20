# MFR documentation

- **[manual.md](manual.md)** — the tool documentation: what every
  pane, dialog, setting and shortcut does, where data lives, known
  limitations.
- **[concepts/](concepts/)** — drafts for features beyond v1, one
  file per feature, with design notes against the current architecture
  and the open questions to settle before implementation.

Conventions:

- The root [README](../README.md) stays the quickstart (build,
  configuration file, one-line descriptions). `docs/manual.md` is the
  reference.
- [plan.md](../plan.md) remains the authoritative milestone list —
  numbers are stable identifiers; the living build order is the
  priority list in [concepts/README.md](concepts/README.md). A
  concept graduates there only when its open questions are settled —
  until then a concept is a proposal, not a commitment.
- Docs are updated in the same commit as the behavior they describe.
- Feature code lives on `feature/<kebab-case>` branches cut from
  `develop`; specs and concepts may be committed directly on
  `develop`. Agents never merge — see AGENTS.md, "Branch workflow".
