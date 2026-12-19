# 008 — Desktop workspace switch reverts to personal: shell navigation never moves the active tab, and URL sync reacts to the explicit switch

Status: accepted — 2026-12-19
Feature: F-011

## Context

Product-pass finding 3 on v2.3.9-fork.5 (desktop app; the browser switch works): clicking a
workspace in the user-panel switcher flickers and lands back in Personal; creating a
workspace also leaves the app in Personal.

The desktop app renders the shell (sidebar / user panel, title bar, global modals) in the
ROOT router — `src/routes/(main)/_layout/index.desktop.tsx` renders `NavPanelShell` beside
`TabHost` — while every tab has its own memory router (`TabHost` / `tabRouterManager`) and
the root router is deliberately frozen (`NavigatorRegistrar.desktop.tsx`,
`useWorkspaceSyncPathname.desktop.ts`).

1. **Shell navigation goes to the frozen root router.**
   `useSwitchWorkspace` (`selfhosted/client/hooks/useSwitchWorkspace.ts`) and
   `CreateWorkspaceModal` (`selfhosted/client/features/WorkspaceSwitcher/CreateWorkspaceModal.tsx`)
   call react-router's `useNavigate`. From the shell that navigates the root router only —
   the active tab's memory router never moves, so the tab URL stays at the personal path.
   The existing fix for this pattern is `useWorkspaceAwareNavigate`
   (`@/features/Workspace/useWorkspaceAwareNavigate`): its desktop twin routes to the active
   tab (`appNavigate.desktop` → `navigateActiveTab`), as documented in
   `useWorkspaceAwareNavigate.desktop.test.ts` (device-share modal) and used by
   `WorkspaceTeams`.
2. **URL sync treats the explicit switch as a URL-driven revert.**
   `useWorkspaceUrlSync` (`src/features/Workspace/useWorkspaceUrlSync.ts`, mounted globally
   by F-008) keeps the URL as the source of truth and has `activeId` in its layout-effect
   deps. An explicit switch sets the store first (`setActiveWorkspaceId`) and then navigates;
   on desktop the active-tab URL (electron store) only catches up when `TabLocationReporter`
   reports the tab's new location after the tab router's navigation commits. In that window
   the effect re-runs because `activeId` changed, reads the old personal pathname and calls
   the silent `switchToPersonal()` — the flicker and the revert.

In the browser both pieces are fine: one router, and the location updates synchronously with
the navigation.

## Decision

F-011:

1. `useSwitchWorkspace` navigates through `useWorkspaceAwareNavigate` instead of
   react-router's `useNavigate` (explicit switches only keep their side effects; the silent
   variant still navigates nothing).
2. `CreateWorkspaceModal` replaces its `useNavigate` with the same hook for the post-create
   `/${slug}` navigation.
3. `useWorkspaceUrlSync` stops reacting to an `activeId`-only change: the active id is no
   longer an effect dependency; the effect compares against the current active id when it
   runs (latest-value ref or `getActiveWorkspaceId()`). Its triggers stay `pathname`, the
   workspace list and `isLoading`, so URL changes still reconcile: slug → `switchWorkspace`,
   personal/reserved → `switchToPersonal`, unknown slug → untouched, loading → defer.
4. Regression tests, red on base: `selfhosted/__tests__/desktopWorkspaceSwitch.test.tsx`
   exercises the desktop shell wiring (electron-store tab URL + desktop
   `useWorkspaceSyncPathname`, desktop `useWorkspaceAwareNavigate` and `appNavigate` via the
   platform-twin `vi.mock` pattern) and asserts that clicking a workspace keeps
   `activeWorkspaceId` on the workspace and moves the active tab URL to `/slug` (also with a
   delayed tab-URL report), that an active-id-only change with a still-personal tab URL does
   not flip back to personal, and that creating a workspace navigates the active tab.
5. `docs/selfhosted/SELFHOSTED.md`: add `src/features/Workspace/useWorkspaceUrlSync.ts` (plus
   any other upstream file the candidate changes, e.g. the two URL-sync test files if the
   getter is used) — the listed set equals the previous set ∪ upstream files changed.

## Consequences

- Switching and creating workspaces from the desktop shell behaves like the browser, with no
  flip back to Personal.
- One more upstream file is touched (`useWorkspaceUrlSync.ts`, a small dep/read change); the
  inventory grows by it (43 → 44, or 46 if both upstream URL-sync tests are edited).
- Web behavior is unchanged: the web `useWorkspaceAwareNavigate` wraps the same
  `useNavigate` and the path is already prefixed, so `buildWorkspaceAwarePath` returns it
  unchanged.

## Alternatives

- Call `appNavigate` directly in `useSwitchWorkspace`: the web `appNavigate` relies on the
  global stable navigate; the hook also keeps tab-context callers correct and matches
  `WorkspaceTeams`.
- Fix only the navigation: the switch would flicker workspace → personal → workspace while
  the tab's lazy navigation commits.
- Fix only the URL-sync deps: the click would still only move the frozen root router and
  the tab would stay personal.

## Revisit if

- Upstream changes the shell/tab router split or rewrites `useWorkspaceUrlSync` — re-check
  the effect deps when merging upstream.
