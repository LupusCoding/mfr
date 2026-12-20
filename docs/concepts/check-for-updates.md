# Check for updates

Status: **draft** · Added: 2026-12-20 · Milestone: none yet

## Motivation

Users run a build and never learn that a newer release exists.
The version hint (milestone 19) shows *what* is running; this
concept covers finding out *whether it is newer than what's out
there* — and how an update would actually reach the user.

## Proposal (to be specified)

Covers **both halves**:

1. **Checking** — how/when the app learns a new version exists
   (release feed, GitHub tags, manual check button, …).
2. **Update process** — how the user gets from "there is a newer
   version" to running it (download, platform differences, restart,
   whether anything is automated at all).

## Open questions (to settle in the spec)

- Source of truth for "latest version" and how it is compared to
  `version.Version` (including untagged `dev` builds).
- When the check runs: startup, periodic, or user-triggered only;
  network/privacy expectations.
- What the UI shows: footer hint, settings button, dialog, "new
  features" dialog integration (see the sibling concept).
- Update *process* per platform: Linux (distro packages vs binary),
  macOS (once the Mac arrives), Windows (deferred build support).
  Automatic download/install vs link-out to the releases page.
- Offline/graceful failure behavior; no hard dependency on network
  availability at startup.

## Decisions

| Question | Decision |
|---|---|
| — | awaiting spec (user will detail later) |

## Out of scope

- The "new features" dialog (post-update onboarding) is a separate
  concept; this one ends at "update available → update applied".
