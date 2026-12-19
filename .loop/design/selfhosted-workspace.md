# Self-hosted workspace epic — design notes

The implementation design is already written and reviewed on `feat/workspace-phase-0`:

- `docs/selfhosted/CONTEXT.md` — invariants I1–I8, layout, environment notes
- `docs/selfhosted/SELFHOSTED.md` — the inventory of upstream files the overlay touches
- `docs/selfhosted/REVIEW.md` — the review contract

This file only records how the epic lands on `main` now.

## State on 2026-12-18

- Overlay branch: `feat/workspace-phase-0` @ `f2bb3d9ccc`, 35 commits on `main@2.3.6`
  (`fb729deeb5`), 121 files / ~11.8k lines, RV-0 approved.
- `main`: `5967162e0a`, version 2.3.9, 762 commits ahead of the overlay base, includes the
  GitHub skill sync (F-001–F-006).
- Trial merge of the two (``git merge-tree``): one content conflict,
  `apps/server/src/routers/lambda/agentQuota.ts`; four clean auto-merges
  (`agentQuota.ingestSnapshot.test.ts`, `packages/business/const/src/index.ts`,
  `packages/const/src/apiKeyScope.ts`, `src/features/AgentTasks/AgentTaskDetail/TopicChatDrawer/index.tsx`).
- Router drift on the merged tree: `agentInbox.ts` and `agentSkillRegistry.ts` are new
  workspace-scoped routers upstream (both compose `wsCompatProcedure`, both need an entry
  in `selfhosted/__tests__/fixtures/workspaceScopedRouters.ts`); `agentShare.ts` (listed
  in the branch's fixture) is gone upstream and must be dropped from the inventory.

## Integration shape

F-007 merges `feat/workspace-phase-0` into the attempt branch (based on `main`) with a
merge commit (parents: `main` base and `f2bb3d9ccc`). `loop verdict` fast-forwards `main`
to the merge commit, so the 35 overlay commits stay in history. No rebase.

The merge keeps both sides of `agentQuota.ts`: 2.3.9's agentQuota behaviour and the WS-19
workspace-id validation.

## Git skill sync × workspace seam

On `main` the skill-sync data layer is already workspace-aware:

- skill procedures compose `wsCompatProcedure` → `ctx.workspaceId`; `withScopedPermission`
  gates writes by role (`agent:update`);
- `skill_sync_credentials` and `skill_sync_deliveries` carry nullable `workspace_id`;
- `SkillSyncCredentialModel` / `SkillSyncDeliveryModel` / `AgentSkillModel` are
  constructed with `(db, userId, workspaceId)`;
- `applySkillSyncPush` builds its importer with `credential.workspaceId`, so a workspace
  token's deliveries and skill updates stay inside that workspace.

So the overlay's `cloudWorkspaceAuth` + X-Workspace-Id injection make the Git sync
surfaces work in workspace mode without new code. Checked on merged `main` (F-009,
2026-12-19): procedures run on `wsCompatProcedure`, writes on `withScopedPermission('agent:update')`
(owner/admin `:all`, member `:owner`, viewer refused), the credential/delivery models are
constructed with `ctx.workspaceId` and credentials are creator-scoped inside a workspace,
`applySkillSyncPush` builds its importer with `credential.workspaceId`, and the webhook
reads the scope from the bearer credential row. No gap, so no contract; the product-pass
checklist covers it on the deployed build (`.loop/design/release-and-product-pass.md` §3 item 9).

## WS-16

Fixed by F-008 (`b2933aad78`): the Next proxy matcher gained one negative-lookahead entry
covering slug paths (`.loop/decisions/005-ws16-deep-link-root-cause.md`), and
`selfhosted/client/BusinessGlobalProvider.tsx` mounts `useWorkspaceUrlSync()` behind a
one-line re-export. Regression tests fail on base and pass on the fix.
