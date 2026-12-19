# 010 — Mobile/PWA has no way into a workspace: the switcher only lives in the desktop user panel

Status: accepted — 2026-12-19
Features: F-014

## Context

Product-pass finding 5 on v2.3.9-fork.5 (Diamond, on a phone): "there's no way
to go into a workspace" in the progressive web app / mobile view. Audited the
mobile surface:

- The only workspace switcher is `UserPanelWorkspaceSection`
  (`selfhosted/client/features/WorkspaceSwitcher/index.tsx`), mounted in the
  desktop user-panel popover. Mobile has no user panel: the bottom tab bar
  (`src/routes/(mobile)/_layout/NavBar.tsx`) is Chat `/agent`, Marketplace,
  Me `/me` (with `escape: true`), and the Me page
  (`src/routes/(mobile)/me/(home)/index.tsx`) renders `UserBanner` + `Category`
  + watermark — Profile, Settings, the business cells, Get desktop app, docs /
  feedback / changelog. No workspace row anywhere.
- Mobile DOES mount the workspace routes (`mobileWorkspaceRoutes` under `/` and
  `/:workspaceSlug`, `src/spa/router/mobileRouter.config.tsx`) and
  `useWorkspaceUrlSync` sets the scope from the URL, so a `/{slug}` link works
  on mobile (F-008 / F-010) — but nothing in the mobile UI links to one.
- `/me` is a reserved root segment (`src/features/Workspace/rootSegments.ts`),
  so opening the Me tab silently aligns the store to personal scope; the Me
  page always renders from a personal baseline (me/settings stay personal-only,
  per the mobile router comment).
- The Me page already has a business seam for extra cells:
  `src/routes/(mobile)/me/(home)/features/useCategory.tsx` inserts
  `businessMeCells = useBusinessMeCells()` between the Settings group and "Get
  desktop app" when `isLoginWithAuth`. `useBusinessMeCells` lives at
  `src/business/client/features/User/useBusinessMeCells.tsx` and is the OSS
  stub returning `[]`. `CellProps` (`src/components/Cell/index.tsx`) supports
  `icon` (`IconProps['icon']` — accepts a ReactNode such as `WorkspaceAvatar`),
  `label` (string | ReactNode), `onClick` and `type: 'divider'`. This is the
  same one-line-re-export shape as the existing business seams
  (`UserPanelWorkspaceSection.tsx` → `@/selfhosted/client/features/WorkspaceSwitcher`,
  `useActiveWorkspace.ts`, …).

## Decision

**F-014 — mobile workspace switcher on the Me page through the useBusinessMeCells seam.**

- `src/business/client/features/User/useBusinessMeCells.tsx` becomes a one-line
  re-export of `@/selfhosted/client/features/WorkspaceSwitcher/useMobileWorkspaceCells`
  (default export, same `(): CellProps[]` signature). The mobile Me page
  (`useCategory.tsx`) is not edited.
- New selfhosted hook
  `selfhosted/client/features/WorkspaceSwitcher/useMobileWorkspaceCells.tsx`
  returns the switcher cells, in order:
  - **Personal** — label `t('workspace.scope.personal', { defaultValue: 'Personal' })`
    with an icon; `onClick` → `switchToPersonal()` from `useSwitchWorkspace()`
    (explicit switch: persists and navigates `/`).
  - **one cell per workspace** from `useWorkspaces()`, in list order: the cell
    shows the workspace avatar (`WorkspaceAvatar` with the workspace's avatar
    and name) and the workspace name as its label; `onClick` →
    `switchWorkspace(workspace.id)` (explicit switch: persists and navigates
    `/${slug}`, which URL sync resolves to that workspace on mobile).
  - **Create workspace** — label
    `t('workspace.create.entry', { defaultValue: 'Create workspace' })` with a
    plus icon; `onClick` → `openCreateWorkspaceModal()` from
    `./CreateWorkspaceModal` (the same modal as desktop; with F-011 it uses
    the workspace-aware navigate).
  - a trailing `{ type: 'divider' }` cell, because the Me page appends these
    cells before `getDesktopApp` (the preceding Settings group already ends
    with a divider — no leading divider).
  - zero workspaces → Personal + Create workspace + divider (the desktop
    switcher's no-dead-end rule).
- Same locale keys as the desktop switcher, with the same `defaultValue`
  fallbacks, namespace `common` — no locale file edits.
- No changes to the mobile router, the Me page components, `useCategory.tsx`,
  `Cell`, or the bottom tab bar.

## Consequences

- On mobile/PWA the Me tab lists Personal, every workspace the caller belongs
  to, and Create workspace; tapping a row enters that workspace at `/{slug}`.
- Upstream file newly touched:
  `src/business/client/features/User/useBusinessMeCells.tsx` (one-line
  re-export) → +1 `docs/selfhosted/SELFHOSTED.md` row.
- The URL stays the source of truth: `/me` still forces personal scope, and
  the rows themselves are explicit switches (persisted).
- Test: new `selfhosted/client/features/WorkspaceSwitcher/useMobileWorkspaceCells.test.tsx`
  renders the hook through the upstream stub (so the seam wiring is covered):
  red on base (the stub returns `[]`), green after. The existing mobile Me
  `useCategory.test.tsx` and the desktop switcher `index.test.tsx` keep
  passing unchanged.

## Alternatives

- Mount `UserPanelWorkspaceSection` directly in the mobile Me page: needs an
  upstream page edit (the Me page has no workspace placeholder) and drags the
  popover list styling into a page.
- A single "Workspaces" cell opening a modal with the desktop switcher: an
  extra tap plus a new modal host for the same rows.
- A switcher chip in the mobile home header (`SessionHeader`): the header is
  logo + avatar only, no room for workspace name + list, and it is not where
  the other user-scoped entries live.

## Revisit if

- The cloud mobile build adds its own workspace switcher to the Me page (the
  business seam then needs re-checking against it).
- The Me page grows a section-header mechanism or a dedicated mobile switcher
  route.
