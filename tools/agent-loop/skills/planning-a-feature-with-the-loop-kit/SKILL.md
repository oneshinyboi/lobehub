---
name: planning-a-feature-with-the-loop-kit
description: Use when the user has a nameable outcome and it must become a spec, feature list and loop-kit contract — repo recon, the intake questions, acceptance commands vs manual checks, feature sizing, and the pre-dispatch self-check.
---

# Planning a feature with the loop kit

## When to use

Use when the outcome is nameable — who, what, and what must not change — and it must become a spec, a feature list and one contract per feature. For an unformed request, use `researching-options-before-building` first.

Assumes the kit is vendored at `tools/agent-loop/`. `setting-up-feature-tasks-with-an-evaluator` owns the command mechanics; this skill decides what goes in the contract.

## Phase 0 — Recon

Read, in order: `.loop/spec.md`, `.loop/repo-notes.md`, `.loop/init.sh`, `AGENTS.md` or `CONTRIBUTING.md` if present, the package manifest, the test config, and the directories the change will touch. Run `lh whoami >/dev/null 2>&1 && node tools/agent-loop/bin/loop.mjs doctor`.

Done when you can name: install command, dev server and port, test commands by layer, seed/fixture path, required services, and the paths the feature will change. Never ask what these files answer.

## Phase 1 — Frame

One sentence, three slots:

> After this ships, <who> can <what>, and <what> is still true.

If you cannot fill all three, the request is not ready. Go back to Explore.

Choose the change type — new app, feature, bug fix, refactor, docs, infra — because it determines the contract shape.

Choose the smallest valuable slice. For a new app that is the walking skeleton: one real path through UI, API, data and deploy.

## Phase 2 — Clarify

One batch, at most five questions, before the spec. One per bucket:

| Bucket | Ask | Feeds |
|---|---|---|
| Outcome | who uses it, what changes for them | spec, `provides` |
| Boundary | what must not change; what would make you reject it | `outOfScope`, `invariants` |
| Proof | how would you check it by hand? | commands and manual |
| Environment | server, database, seed, browser, credentials | command fitness |
| Risk | the failure you would hate | negative tests, invariants |

Rules:

- Every question carries a default: "if you don't care, I'll assume X."
- Ask when being wrong is expensive; assume when it is cheap. Data model, auth, public API, vendor and destructive operations are expensive. Copy, layout and sort order are cheap.
- Record every assumption as A1, A2 in the spec's Assumptions section.
- If the repository answers it, read it instead.
- Stop when every open question is answered or has a recorded default.

## Phase 3 — Specify

`.loop/spec.md`, one page: outcome, users, constraints, non-goals, assumptions, open questions.

Phrase behaviour with EARS:

| Pattern | Shape |
|---|---|
| always true | The system shall … |
| state | While <state>, the system shall … |
| event | When <event>, the system shall … |
| fault | If <fault>, then the system shall … |
| optional | Where <feature>, the system shall … |

One response per statement. No unquantified adjectives: replace "fast", "secure", "works" with a threshold or an observable.

Feature sizing: one observable outcome, independently landable, one contract, a diff a reviewer can hold. If a feature needs another feature to be useful, it is not a feature — it is a slice.

Only fully specify the next feature. Plan the list; write each contract when its turn comes.

## Phase 4 — Encode

### `paths`

The directories the feature touches, plus the test directory. Every changed file must match. Never `**`, never the repo root, never a single file unless the feature is that file. If an existing test spec changes, it must be inside `paths`.

### `provides` and `invariants`

`provides` is new observable behaviour, one statement per claim. `invariants` is what must remain true — scoping, auth, data integrity, a performance ceiling. Both in EARS. If a claim cannot be observed, it is not a claim.

### `acceptance.commands`

The mechanical gate. `loop verdict` re-runs every command in a detached worktree at the SHA under `bash -o pipefail -e`, fifteen minutes each.

| Test | Question |
|---|---|
| Red | does it fail on base, for the reason the feature fixes? |
| Green | does the candidate make it pass? |
| Hermetic | no network, credentials or external service? |
| Self-starting | works in a clean worktree with no `init.sh` and no `node_modules`? |
| Fast | under about ten minutes? |
| Specific | names the suite or file, not the whole repository? |

Rules:

- Prefer the repository's existing command. Add the narrowest command that would fail without the feature.
- Run the red test on the base branch before dispatch. If it passes, it does not test the feature.
- One command per claim. If a command covers three claims ambiguously, split it.
- Start what it needs: Playwright `webServer`, or a command that starts and stops its own server. Do not background and `wait` with no operands.
- No `install`, no `curl` to the internet, no `sleep`-based waits.
- A missing binary, a signal or a timeout is `error`, not `fail`. It spends a verification round, not an attempt.

### `acceptance.manual`

Only for what a command cannot decide. Allowed reasons:

1. Visual or spatial — layout, colour, motion.
2. Copy and tone.
3. Cross-browser or device.
4. Exploratory — "try to break it".
5. Performance perception.
6. A third party that cannot run locally.

If none apply, it is a command. Write four lines:

```
Setup: <seed, server, URL>
Action: <literal steps>
Expect: <observable, with numbers or copy>
Fail if: <the specific thing that counts as failure>
```

Maximum five. No "works", "correct", "good", "fast", "proper". A flaky test moved here is still flaky; it is just unenforced.

### `testPolicy`

Default: `newTests: allowed`, `delete: forbidden`, no `skip` / `only` / `todo`. `allowedModifications` lists exact existing test paths and why. If the feature *is* a test change, say so in `description`.

### `outOfScope`

Name the adjacent things a well-meaning implementer would touch: auth middleware, the schema, the billing page, the shared component. Naming them is cheaper than rejecting a submit.

### `description`

What the implementer sees first. One paragraph: the behaviour, the design document path, and the one thing not to do.

## Phase 5 — Ratify

Read the contract as five people:

1. **Implementer** — can I build exactly this without asking?
2. **Evaluator** — can I decide pass or fail with only this and the repository?
3. **Verifier** — will every command run clean in fifteen minutes?
4. **Adversary** — what is the cheapest way to fake a pass? Close it.
5. **User** — is this what I asked for, in my words?

Then render with `loop contract F-00X --render`, show it to the user with the assumptions, and dispatch on "go". One message, not a review task.

## Contract shapes

| Change | `provides` | `commands` | `manual` | Watch |
|---|---|---|---|---|
| New app | walking skeleton | build + one e2e happy path | renders, flow feels right | no "scaffold the project" |
| Feature | one behaviour, EARS | narrowest failing test | visual or copy only | no bundling |
| Bug fix | expected behaviour | regression test that fails on base | only if visual | `invariants` = unchanged list |
| Refactor | no observable change | existing suite + characterization test | one spot-check | without the test it is unverifiable |
| Docs | the document exists and is accurate | build or link check | read it | commands are weak |
| Infra | service up and healthy | config, plan or health check | post-deploy smoke | destructive commands |

## Worked example

"Add a share button to the report page."

Recon: Next.js, `pnpm test`, Playwright in `e2e/`, dev server on :3000, seed `pnpm seed:demo`.

Frame: after this ships, a workspace member can copy a report link, and report permissions still hold.

Questions: link scope, expiry, revoked-link behaviour. Defaults: workspace-only, no expiry, 404.

Spec: "When a member clicks Share, the system shall copy a link that opens the report for workspace members." "If a non-member opens the link, then the system shall return 404."

Contract:

```json
{
  "paths": ["app/reports/**", "components/share/**", "e2e/**"],
  "provides": [
    "When a member clicks Share, the system shall copy a workspace-scoped link."
  ],
  "invariants": ["Only workspace members can open a shared link."],
  "acceptance": {
    "commands": [
      "pnpm typecheck",
      "pnpm exec playwright test e2e/share.spec.ts"
    ],
    "manual": [
      "Setup: `pnpm seed:demo`, dev server on :3000. Action: open /reports/r1 as member@demo, click Share. Expect: the button shows 'Copied' and the clipboard holds /r/r1. Fail if: the button shows Copied without a URL, or the console logs an error."
    ]
  },
  "testPolicy": { "newTests": "allowed", "delete": "forbidden", "allowedModifications": [] },
  "outOfScope": ["auth middleware", "report schema"]
}
```

The red test: `e2e/share.spec.ts` fails on base because the button does not exist. The manual check covers the copy feedback, which the test does not assert.

## Anti-patterns

| Pattern | Why it fails |
|---|---|
| `npm test` as the only command | passes on base; proves nothing |
| `manual: ["works correctly"]` | unfalsifiable; the evaluator cannot fail it |
| `paths: ["**"]` | the scope check becomes decoration |
| Three behaviours in one contract | a FAIL cannot tell you which one broke |
| A manual check for something a test can assert | unenforced work |
| A flaky test moved to manual | still flaky, now invisible |
| Contract written before the spec | the contract becomes the spec |
| Widening `paths` to get a submit through | the scope check stops meaning anything |

## Gotchas

- The contract is frozen at dispatch. `task create` pins the hash and `submit` / `verdict` reject a changed one. Revise only through `contract_defect` and `loop contract accept`.
- The verifier does not run `.loop/init.sh`. Only the implementer does.
- A fresh verify worktree has no `node_modules`.
- `verdict` holds the ledger lock for the whole acceptance run; other loop commands wait sixty seconds and then fail.
- `acceptance.manual` is inlined in the evaluator's task but never executed. It is a prompt, not a gate.
- The evaluator gets the contract and the SHA. It does not get the spec or the design document unless `description` names it.
