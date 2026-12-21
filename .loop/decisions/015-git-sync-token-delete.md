# 015 — Hard-delete sync tokens (their delivery rows cascade)

Status: accepted
Date: 2026-12-20

## Context

A sync token can only be revoked: `revoked_at` is stamped and the row stays in the Sync
tokens list for ever (`SkillSyncCredentialModel.revoke`). The owner asked for deletion —
old and test tokens cannot be removed from the list.

`skill_sync_deliveries.credential_id` is a NOT NULL FK to `skill_sync_credentials.id` with
`ON DELETE CASCADE`. A hard delete of the credential therefore also deletes the delivery
rows recorded with that token.

## Decision

Add a hard delete end to end: `SkillSyncCredentialModel.delete(id)` (caller's own rows,
personal vs workspace scope, active or revoked; true when a row went, false for unknown or
another owner's), the `deleteSyncCredential` procedure, `agentSkillService.deleteSyncCredential`
and a Delete action on every row of the Sync tokens card behind a confirmation.

The delivery rows of the deleted token go with it (existing FK cascade). No schema change,
no migration. Revoke stays as it is (the Revoke button, the Revoked tag, the listed row).

## Consequences

- Deleting a token answers 401 at once and removes it from the list.
- Its deliveries disappear from Recent deliveries — with a single token in use, deleting it
  clears the delivery log.
- No migration and no new column.

## Alternatives

- **Make `credential_id` nullable with ON DELETE SET NULL** so delivery history outlives the
  token — rejected for this slice: a migration plus type/test churn; revisit if keeping the
  history matters.
- **Delete only revoked tokens** — rejected: the owner may want an active or leaked token
  gone outright.
- **Keep revoke only** — rejected: rows accumulate without a way to remove them.

## Revisit if

Delivery history outliving a token is wanted (then the nullable-credential migration), or
bulk delete / undo is asked for.
