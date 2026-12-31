# Parity ledger

`ledger.json` is the generated parity ledger of the Electron desktop's surfaces for the native
desktop app (decision 030 §5, design `native-foundation.md` §7). It is derived from the tree by
Go code in this package — no `node_modules`, no network.

## Item kinds

Every item has a stable `id`, a `kind`, its `source` path, a `status` (new items start as
`todo`) and `evidence` (free-form JSON, empty by default).

| `kind`             | derivation                                                                                                    | `id`                                 | `source`                                                         |
| ------------------ | ------------------------------------------------------------------------------------------------------------- | ------------------------------------ | ---------------------------------------------------------------- |
| `route`            | unique `path: '...'` strings under `src/spa/router` (`*.ts`, `*.tsx`, excluding `*.test.ts` and `*.test.tsx`) | `route:<path>`                       | first router file in sorted path order that contains the literal |
| `settings-section` | immediate subdirectories of `src/features/Settings`                                                           | `settings-section:<dir>`             | `src/features/Settings/<dir>`                                    |
| `ipc-endpoint`     | every `@IpcMethod()`-decorated method under `apps/desktop/src/main/controllers/**/*.ts`                       | `ipc-endpoint:<controller>.<method>` | the controller `.ts` file                                        |
| `builtin-tool`     | every `packages/builtin-tool-*` directory                                                                     | `builtin-tool:<name>`                | `packages/builtin-tool-<name>`                                   |

For IPC endpoints the controller name is the controller file's base name (`AuthCtr`,
`NotificationCtr.mac`, …) and the method name is the decorated class method.

## Regenerate

```sh
cd apps/desktop-mygo && go test ./parity -run TestParityLedger -update
```

Regeneration re-derives the item set from the tree and rewrites `ledger.json`, preserving an
existing item's `status` and `evidence` by `id`, adding new ids as `todo` with empty evidence and
dropping ids that are no longer derived. Re-running it on an unchanged tree leaves `ledger.json`
byte-identical.

## Drift gate

`go test ./parity` (or `go test -count=1 ./parity/...`) re-derives the item set from the tree and
fails when `ledger.json` differs — a missing or extra id, or a changed kind or source — printing
the regeneration command above.
