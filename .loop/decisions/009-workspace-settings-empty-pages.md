# 009 — Workspace settings: General is a cloud stub, and the cloud-only Notifications / Subscription tabs show blank pages

Status: accepted — 2026-12-19
Features: F-012 (General page), F-013 (hide cloud-only tabs)

## Context

Product-pass finding 4 on v2.3.9-fork.5: in workspace settings several tabs open
blank pages. Audited every workspace settings tab against its route target:

- **General** — `src/routes/(main)/[workspaceSlug]/settings/general` renders
  `@/business/client/BusinessSettingPages/WorkspaceGeneral`, which is the OSS
  stub `() => null`. The cloud page was never part of WS-0..WS-19. The server
  side IS there: `workspace.getById`, `workspace.update` (wsAdminProcedure —
  name / slug / description / avatar), `workspace.checkSlugAvailable`; the
  upstream locale keys already exist (`workspace.general.name.*`, `.url.*`
  incl. taken / invalid / confirm, `.save`, `.updateSuccess`, `.updateFailed`,
  `.role.label`, `.id.*`, `.title`, `.subtitle`).
- **Notifications (workspace)** — `WorkspaceNotification` is `() => null`, and
  there is no workspace notification router or model in OSS — cloud-only.
  `useCategory.tsx` lists `WorkspaceSettingsTabs.Notification` in the Workspace
  group unconditionally. (The personal Notification page is real: web/desktop
  notification controls; its business part is gated by `enableBusinessFeatures`.)
- **Subscription group (Plans, Usage, Credits, Budget, Billing)** — all
  `WorkspaceBilling*` pages are `() => null`. CONTEXT.md non-goals: "Do not
  build, restore or enable: billing, credits, plans, subscriptions, spend …".
  `useCategory.tsx` lists the group unconditionally: Plans and Usage always,
  Credits/Budget/Billing behind `canViewBilling` (admin+ in the selfhosted
  permission map). Coding Plans is already hidden (`useCodingPlansTab` → null).
- Everything else in the workspace settings nav renders a real page (members,
  teams, audit log from WS-9/12/13; stats, provider, service-model, storage,
  devices, api key (guard passes through), trash, labels, automations/webhooks,
  about, personal pages mirrored in the account set).

## Decision

**F-012 — build the selfhosted Workspace General page.**

- `src/business/client/BusinessSettingPages/WorkspaceGeneral.tsx` becomes a
  one-line re-export of `@/selfhosted/client/features/WorkspaceGeneral`
  (same pattern as WorkspaceMembers / WorkspaceTeams / WorkspaceAuditLog).
- Selfhosted page, `WorkspaceAdminOnly`-gated like Provider / Service Model,
  using the existing upstream `workspace.general.*` locale keys:
  - **Workspace name** input (prefilled from the active workspace in the
    workspace store).
  - **Workspace URL** (slug) input using the switcher's slug helpers
    (`selfhosted/client/features/WorkspaceSwitcher/slug.ts`), live availability
    via `workspace.checkSlugAvailable` (debounced), the invalid/taken hints,
    and the URL-change confirm modal when the slug differs from the current one
    (rename warning: existing links break).
  - Save → `lambdaClient.workspace.update.mutate({ name, slug })`; on success
    refetch the workspace list into the store (`applyWorkspaces`) and — when
    the slug changed — navigate to `/${newSlug}/settings/general` through
    `useWorkspaceAwareNavigate` (desktop-safe); toast `updateSuccess` /
    `updateFailed`; taken-slug error surfaces on the URL field.
  - Read-only rows: your role (`workspace.general.role.label`) and the
    workspace ID with copy (`workspace.general.id.*`).
  - Not built: avatar upload, delete / leave / transfer (no selfhosted server
    procedures; out of scope).

**F-013 — hide the dead cloud-only tabs when business features are off.**

- `src/features/WorkspaceSetting/hooks/useCategory.tsx`: gate the Subscription
  group and the workspace `Notification` item with the existing
  `enableBusinessFeatures` selector (`false` in this fork, `true` in the cloud
  build). Nothing else in the category list changes; search scope derives from
  these groups so it hides them too.

## Consequences

- Every workspace settings tab in this fork renders a real page.
- Upstream files newly touched: `WorkspaceGeneral.tsx` (F-012 re-export),
  `useCategory.tsx` + `useCategory.test.tsx` (F-013 gate); inventory grows by
  those rows, each with a justification.
- No server, schema, dependency or locale changes (keys reused).

## Alternatives

- Hide General too: leaves the workspace name/URL uneditable, which users need
  (e.g. a bad slug chosen at creation).
- Build workspace notification settings: needs a new server model/router for a
  cloud-only IM delivery feature — out of scope for this epic.
- Build billing pages: explicitly a non-goal.

## Revisit if

- Upstream ships the real General page in OSS / changes `useCategory.tsx`:
  re-check the gate and the re-export when merging upstream.
