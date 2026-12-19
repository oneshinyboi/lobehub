# Upstream files touched by the self-hosted build

Generated from `git diff --name-only fb729deeb5..HEAD` (full tree, no path
restriction), not from memory. The earlier `-- src packages apps` path scope
silently dropped `tsconfig.json` at the repo root; that scope is gone. **48 files.** If a
merge conflicts in a file that is not listed here, the work went out of scope —
or this file is stale. Regenerate it before continuing rather than editing by hand.

`Shape` is what the change looks like in a diff, which is what determines rebase
cost. `re-export` means the file carries no logic of ours and a conflict resolves
by taking upstream's version and re-adding one line.

| File                                                                            | Shape                                                                                                                          | Task      |
| ------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------ | --------- |
| `apps/server/src/routers/lambda/__tests__/agentQuota.accountVisibility.test.ts` | \~13 lines                                                                                                                     | WS-19     |
| `apps/server/src/routers/lambda/__tests__/agentQuota.ingestSnapshot.test.ts`    | \~13 lines                                                                                                                     | WS-19     |
| `tsconfig.json`                                                                 | alias + include — `@/selfhosted/*` mapping and the `selfhosted/**` include that puts the overlay inside the type-check program | WS-0      |
| `pnpm-workspace.yaml`                                                           | \~1 line (override pin — justified below)                                                                                      | F-009     |
| `apps/server/src/routers/lambda/agentAvailability.ts`                           | re-export                                                                                                                      | WS-17     |
| `apps/server/src/routers/lambda/agentQuota.ts`                                  | re-export                                                                                                                      | WS-19     |
| `packages/business-server/src/lambda-routers/workspace.ts`                      | re-export                                                                                                                      | WS-2      |
| `packages/business-server/src/lambda-routers/workspaceAuditLog.ts`              | re-export                                                                                                                      | WS-13/18  |
| `packages/business-server/src/lambda-routers/workspaceMember.ts`                | re-export                                                                                                                      | WS-7/8/10 |
| `packages/business-server/src/lambda-routers/workspaceTeam.ts`                  | re-export                                                                                                                      | WS-11     |
| `packages/business-server/src/trpc-middlewares/rbacPermission.ts`               | re-export                                                                                                                      | WS-14     |
| `packages/business-server/src/trpc-middlewares/workspaceAuth.test.ts`           | deleted                                                                                                                        | WS-1/1b   |
| `packages/business-server/src/trpc-middlewares/workspaceAuth.ts`                | re-export                                                                                                                      | WS-1/1b   |
| `packages/business/const/src/index.ts`                                          | \~14 lines                                                                                                                     | WS-15     |
| `packages/const/src/apiKeyScope.ts`                                             | \~4 lines                                                                                                                      | WS-11     |
| `src/business/client/BusinessDesktopRoutes.tsx`                                 | \~4 lines                                                                                                                      | WS-8      |
| `src/business/client/BusinessGlobalProvider.tsx`                                | re-export                                                                                                                      | WS-16     |
| `src/business/client/BusinessSettingPages/WorkspaceAuditLog.tsx`                | re-export                                                                                                                      | WS-18     |
| `src/business/client/BusinessSettingPages/WorkspaceGeneral.tsx`                 | re-export                                                                                                                      | F-012     |
| `src/business/client/BusinessSettingPages/WorkspaceMembers.tsx`                 | re-export                                                                                                                      | WS-9      |
| `src/business/client/BusinessSettingPages/WorkspaceTeams.tsx`                   | re-export                                                                                                                      | WS-12     |
| `src/business/client/features/User/UserPanelWorkspaceSection.tsx`               | re-export                                                                                                                      | WS-5      |
| `src/business/client/features/User/useBusinessMeCells.tsx`                      | re-export                                                                                                                      | F-014     |
| `src/business/client/hooks/useActiveWorkspace.ts`                               | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useActiveWorkspaceId.ts`                             | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useActiveWorkspaceSlug.ts`                           | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useFetchWorkspaceMembers.ts`                         | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useHasActiveWorkspace.ts`                            | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useHasWorkspace.ts`                                  | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useIsWorkspaceLoading.ts`                            | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useIsWorkspaceOwner.ts`                              | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useIsWorkspaceViewer.ts`                             | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useSwitchWorkspace.ts`                               | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useWorkspaceMemberProfiles.ts`                       | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useWorkspaceMembers.ts`                              | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/hooks/useWorkspaces.ts`                                    | re-export                                                                                                                      | WS-3/10   |
| `src/business/client/trpc-headers.ts`                                           | \~21 lines                                                                                                                     | WS-4      |
| `src/features/AgentTasks/AgentTaskDetail/TopicChatDrawer/index.tsx`             | \~2 lines                                                                                                                      | WS-15     |
| `src/features/SharePopover/shareFlag.test.ts`                                   | \~51 lines                                                                                                                     | WS-15     |
| `src/features/Workspace/useWorkspaceUrlSync.ts`                                 | \~6 lines (active id read from a ref; not an effect dep)                                                                       | F-011     |
| `src/features/WorkspaceSetting/hooks/useCategory.tsx`                           | \~10 lines (gate Subscription group and workspace Notification on `enableBusinessFeatures`)                                    | F-013     |
| `src/features/WorkspaceSetting/hooks/useCategory.test.tsx`                      | \~105 lines (business-feature gate tests)                                                                                      | F-013     |
| `src/hooks/usePermission.ts`                                                    | re-export                                                                                                                      | WS-14     |
| `src/proxy.ts`                                                                  | \~1 line (matcher entry — justified below)                                                                                     | WS-16     |
| `src/routes/(main)/agent/features/Conversation/Header/HeaderActions/index.tsx`  | \~2 lines                                                                                                                      | WS-15     |
| `src/routes/(main)/agent/features/Conversation/Header/ShareButton/index.tsx`    | \~2 lines                                                                                                                      | WS-15     |
| `src/routes/(main)/group/features/Conversation/Header/ShareButton/index.tsx`    | \~2 lines                                                                                                                      | WS-15     |
| `src/routes/(main)/invite/[token]/index.tsx`                                    | re-export                                                                                                                      | WS-8      |

## Justified non-re-export changes

- `pnpm-workspace.yaml` (F-009) — **one override line** pinning
  `remark-cjk-friendly: 2.3.4` next to the existing mdast pins.
  `remark-cjk-friendly@2.3.5` moved `mdast-util-to-markdown` from a dependency to a
  peer of `mdast-util-to-markdown-cjk-friendly@1.0.3`, so the
  `mdast-util-to-markdown-cjk-friendly>mdast-util-to-markdown` selector override no
  longer applies; the peer resolves to the global `mdast-util-to-markdown: 2.1.2`
  pin (no attention API) and every Markdown message throws a Render Error
  `Expected a handler with the attention API`. 2.3.4 is the last release whose CJK
  extension declares mdast as a dependency, so the override restores a nested 2.2
  copy for it while the root stays on the 2.1.2 performance pin. An override cannot
  be expressed as a re-export.

- `src/proxy.ts` (WS-16) — **one `config.matcher` entry**. `config.matcher` is a
  literal allowlist, so a direct request or hard reload of an arbitrary workspace slug
  (`/team-a`, `/team-a/agent/inbox`) matched none of the entries; Next skipped the
  middleware and rendered `src/app/not-found.tsx`, which redirects to `/`. The added
  negative-lookahead entry matches slug-shaped paths while excluding the backend/static
  prefixes (`api`, `trpc`, `webapi`, `oidc`, `oauth`, `_next`, `_spa`, `_spa-auth`,
  `_spa-share`, `_spa-workbench`, `f/`, `market/`, `assets`), the real internal Next route
  prefixes (`spa`, `spa-auth`, `spa-share`, `spa-workbench`, each with a `(?:/|$)`
  boundary), serialized route-variant prefixes (`(?:[a-z]{2}(?:-[A-Z]{2})?)__[01](?:/|$)`)
  and any path carrying a file extension. Excluding the internal route and variant targets
  matters in Docker, where `MIDDLEWARE_REWRITE_THROUGH_LOCAL=1` turns every rewrite into a
  local HTTP request that re-enters the middleware: the rewrite target (`/spa/<variants><path>`,
  `/spa-auth/<locale><path>`, `/spa-share/<locale><path>`, `/spa-workbench/<locale><path>`,
  or `/<variants>/<path>`) would otherwise match the catch-all again and loop until the
  proxy socket hung up. The existing middleware already rewrites any non-Next route to
  `/spa/<variants>/<path>`, so no handler logic changes. A matcher array entry cannot be
  expressed as a re-export; keeping it to this single entry keeps the rebase cost to one
  line. (`src/business/client/BusinessGlobalProvider.tsx` is a plain one-line re-export of
  `selfhosted/client/BusinessGlobalProvider.tsx`, which mounts `useWorkspaceUrlSync`.)

- `src/features/Workspace/useWorkspaceUrlSync.ts` (F-011) — **small edit (\~6 lines)**.
  The layout effect no longer lists `activeId` as a dependency; it reads the latest
  active id from a ref instead, so an explicit switch (store updated before the desktop
  active tab reports its new URL) cannot re-run the effect against the stale personal
  pathname and silently switch back to personal. The effect still triggers on
  `pathname`, `workspaces` and `isLoading`.

- `src/features/WorkspaceSetting/hooks/useCategory.tsx` (F-013) — **small edit
  (\~10 lines)**. The workspace `Notification` tab and the whole `Subscription` group
  (`Plans`, `CodingPlans`, `Usage`, `Credits`, `Budget`, `Billing`) are cloud-only pages
  whose OSS entries are `() => null` stubs, and billing/credits/plans/subscriptions are
  explicit non-goals (docs/selfhosted/CONTEXT.md). Both are gated with the existing
  `enableBusinessFeatures` server-config selector (false in this fork, true in the cloud
  build) so the sidebar only lists working pages. No new flag, permission change or
  search-scope change is needed — search scope derives from these groups.

- `src/features/WorkspaceSetting/hooks/useCategory.test.tsx` (F-013) — **test update
  (\~105 lines)**. Covers the new gate: the default wrapper (business features off)
  asserts that no Subscription tab and no workspace Notification item is listed, while
  a business-enabled wrapper keeps the previous expectations for the Subscription group
  and workspace Notification (including `canViewBilling` and Coding Plans ordering).

## Rebase runbook

1. **Pin** to a release tag, not `main` tip. `main` is already an ancestor of the
   integration branch, so upstream merges are deliberate rather than accidental.
2. **Merge upstream into the integration branch** between tasks, never mid-task.
3. Conflict in a listed `re-export` file → take upstream's version, re-add the one
   line, run `pnpm type-check`. Expected cost: minutes.
4. Conflict in an **unlisted** file → stop. Either the work drifted out of scope,
   or this inventory is stale. Regenerate it before continuing.
5. `pnpm type-check` is the merge acceptance test: a re-export whose signature
   changed upstream fails there, not in production.
6. Re-run `pnpm vitest run selfhosted` after every merge. The WS-6 matrix invokes
   every procedure carrying `cloudWorkspaceAuth` by function identity, so a
   middleware that silently stops composing is caught by the suite, not by a user.

## Note on scope

`WorkspaceGeneral` is now implemented in `selfhosted/client/features/WorkspaceGeneral`
(F-012) behind the one-line re-export recorded above: the name/slug form, live slug
availability, the URL-change confirmation and the read-only role / workspace ID rows.
`WorkspaceNotification` still returns `null` upstream; it is cloud-only and remains
deliberately not built (the cloud-only tab is handled separately).
