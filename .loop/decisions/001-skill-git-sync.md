# 001 — Skills sync from a GitHub push, applied automatically

Status: accepted
Date: 2026-12-14

## Context

Skills imported from a GitHub repository are checked for updates only while a
GitHub skill list is on screen (`useGithubSkillUpdates`, ten-minute stale time),
and every update is applied by a click. Nobody keeps that page open, so a
skill can sit stale for weeks.

The owner's skills live in Git and are written by the owner, so the repository
is already the trust boundary: a push to it is as deliberate as an edit in
LobeHub. A second, future consumer exists — a workspace's shared skills
repository — which is why the credential and delivery rows must be scoped by
owner (`user_id` + nullable `workspace_id`), exactly like `agent_skills`.

There is no scheduler in this deployment; the SCM webhook handler says so
explicitly. The trigger therefore has to arrive from GitHub.

## Decision

A GitHub push, delivered to an authenticated LobeHub endpoint, applies the
update to every installed skill tracking that repository and branch.

- **Authentication: a per-owner bearer token**, stored as `sha256(token)`, sent
  by a GitHub Action as `Authorization: Bearer …`. A GitHub Action was already
  the intended wiring, and a bearer header keeps no plaintext secret at rest.
- **Auto-apply by default**, because the repository is the owner's own. It is
  not a silent overwrite: a skill whose local fingerprint differs from what was
  installed is **skipped** and recorded, never replaced.
- **Every delivery is recorded**, per skill, with an outcome and an error —
  auto-apply has no human in the loop, so the log is the only way to see why a
  skill did not move.
- **Owner-scoped from day one**: the token row carries `user_id` and
  `workspace_id`; the webhook resolves the owner from the token and builds the
  importer with that scope. A workspace repository later needs no migration.

## Consequences

Easier: skills are current without anyone thinking about it; the repository
becomes the source of truth; a workspace repo is a `workspace_id`, not a
project.

Harder: an auto-apply failure is invisible unless the surface shows it, so the
delivery log is load-bearing rather than a nicety. The endpoint is public and
must be paranoid about its token.

We give up: native repository webhooks for v1. GitHub's own webhook signs with
an HMAC the server would have to keep in plaintext to verify; a bearer token
sent by an Action is simpler and needs no secret at rest. A path-token variant
for native webhooks is deferred, not rejected.

## Alternatives

- **Native repo webhook with HMAC** — no file in the repository, but requires
  storing the secret reversibly and reimplementing GitHub's delivery ledger.
  Deferred; the same endpoint accepts either later.
- **Reuse the SCM GitHub App webhook** at `/api/webhooks/github` — signature
  verification and a delivery ledger already exist, but the App is install-wide
  (`scmEnv`), not per-user, and on this fork it would mean registering a GitHub
  App. Wrong ownership model for personal skills.
- **A scheduler** — the deployment may not run one, and it burns API quota
  polling repositories that did not change.
- **Widen the pull check** (on app open, on skill use) — cheaper, but still
  never current, and still a click.
- **Notify-only** — rejected by the owner: the repository is trusted, so the
  update should land.

## Revisit if

- A second person gets push access to a synced repository and that stops being
  a trust boundary — then auto-apply becomes per-repository opt-in with review.
- The workspace feature lands and wants a shared repository with permissions
  beyond "who can push to Git".
