# Agent loop kit

A dependency-free workflow for running one feature at a time through a planner, an implementer and an independent evaluator. It works with any git repository and wires into LobeHub tasks.

The invariant is the whole point:

> **The SHA the evaluator checked is the SHA that lands.**

The task-chain rule is just as important:

> **A task finishes through one deterministic end command. A successful command starts the next task before completing the current one.**

The evaluator never runs in the implementer's working tree. It uses a detached worktree at the exact commit and reruns the contract's acceptance commands. A claimed PASS cannot override a failing command or a changed contract.

## Why use the agent-loop-kit

A LobeHub task is a flexible container for work: an agent can create it, do the work and mark it complete. That is fine for small jobs, but the same context usually plans the work, writes the code and decides it is done. The kit keeps LobeHub tasks for dispatch, comments and notifications, and adds the constraints that make the result trustworthy:

- **An independent evaluator, not the author.** The evaluator runs in a fresh context and sees the contract and the candidate SHA, never the implementer's transcript. "It works" is a verdict from another agent that reran the acceptance commands, not a note in the task.
- **A SHA that cannot drift.** The evaluator checks a detached worktree at the exact commit, and `loop verdict` fast-forwards that same SHA onto the base. There is no second merge or re-run on a different commit; if the base moved, landing is refused.
- **A contract before code.** Paths, invariants, acceptance commands, manual checks, test policy and out-of-scope are written and hash-locked before implementation starts. The implementer cannot widen scope, change the contract or silence tests, and the evaluator can send a contract defect back to the planner without spending an implementation attempt.
- **Deterministic gates over self-report.** Acceptance commands run under `bash -o pipefail -e`; a claimed PASS is downgraded when a command fails or the candidate tree is dirty. Every verdict is recorded against the SHA and contract hash.
- **Bounded, routed iteration.** Two implementation attempts by default. An implementation failure gets a fresh implementer with the repair notes; a contract defect goes back to the planner; a verifier error re-verifies the same SHA without spending an attempt. Routine retries do not wake the planner.
- **Durable handoffs and recovery.** `.loop/` is the ledger. Every end command is idempotent, checks LobeHub's real task state, and survives lost responses, crashes, duplicate notifications and two commands racing (exclusive `flock`).
- **One feature in flight.** No parallel writers, no moving base and no half-applied changes: the next feature starts only after the previous SHA is landed and recorded.

The kit does not replace LobeHub tasks — it uses them for dispatch, comments and notifications. What it replaces is the honour system around them.

## How the agents fit together

```mermaid
flowchart TD
    U(["User request"]) --> P["Planner<br/>owns intent, spec, contracts"]

    P --> M{"Outcome and approach<br/>both settled?"}
    M -->|"no — research needed"| EX["Explore<br/>research → evaluate →<br/>decision record → design"]
    EX --> SP["Spec + feature list"]
    M -->|"yes"| SP

    SP --> CT["Contract — one per feature<br/>paths · provides · invariants<br/>commands · manual · testPolicy"]
    CT --> TC["loop task create"]
    TC --> IM["Implementer<br/>one attempt · one worktree · one branch"]

    IM --> SB["loop submit<br/>candidate SHA + manifest"]
    SB --> EV["Evaluator<br/>fresh context · exact SHA<br/>detached worktree"]

    EV --> VD{"loop verdict"}
    VD -->|"pass"| LD["Land the exact SHA<br/>fast-forward the base"]
    VD -->|"fail"| RT["Fresh implementer attempt<br/>while budget remains"]
    VD -->|"contract_defect"| P
    VD -->|"error"| RV["Re-verify the same SHA<br/>up to the cap"]

    RT --> IM
    RV --> EV
    LD --> NT["Planner notified"]
    NT --> P

    CT -.-> A[(".loop/contracts<br/>F-00X.json")]
    TC -.-> B[(".loop/features.json<br/>tasks.json · handoffs.json")]
    VD -.-> B
```

Solid arrows are handoffs or commands; dotted arrows are ledger writes. One feature is in flight at a time. The planner sees outcomes and receipts, never a diff; the evaluator sees the contract and the SHA, never the implementer's transcript.

## Install

Copy the kit somewhere accessible, or run it directly. Node 20+ and git are required; there is no npm install.

```sh
node /path/to/agent-loop-kit/bin/loop.mjs init --project my-app
```

## One-command bootstrap

From a clone of the target repository:

```sh
git clone --depth 1 https://forgejo.veryshiny.net/oneshinyboi/agent-loop-kit.git /tmp/agent-loop-kit
sh /tmp/agent-loop-kit/bootstrap.sh . --project my-app \
  --planner agt_... --implementer agt_... --evaluator agt_...
```

This vendors the kit at `tools/agent-loop/`, runs `loop init`, writes agent IDs into `.loop/config.json` and records the current LobeHub topic when available. It is safe to rerun; an existing `.loop/` is left untouched.

## Planner quickstart

```sh
cd my-repo
node tools/agent-loop/bin/loop.mjs init --project my-app

# Describe the product and conventions
$EDITOR .loop/spec.md
$EDITOR .loop/repo-notes.md
$EDITOR .loop/init.sh

# Add and fill the first contract
node tools/agent-loop/bin/loop.mjs feature add "Audit log page"
$EDITOR .loop/contracts/F-001.json
node tools/agent-loop/bin/loop.mjs contract F-001 --render
git add .loop && git commit -m "Define F-001"

# Provision the first worktree and start the implementer
node tools/agent-loop/bin/loop.mjs task create F-001 --run
```

Do **not** set a LobeHub verify gate, create a parent feature task, add task dependencies or start an evaluator yourself. The end commands perform those handoffs.

The planner waits for a notification. A routine FAIL and retry does not wake the planner; landing, exhaustion, a contract defect or an infrastructure error does. Notifications are sent with `lh notify` and only for those terminal outcomes.

## Implementer end command

The implementer works in the attempt worktree, commits and runs:

```sh
node tools/agent-loop/bin/loop.mjs submit \
  --feature F-001 --base <base-sha> --head <candidate-sha>
```

`submit` computes the manifest from git and enforces:

- the current task is the registered top-level implementer task;
- base/head commits exist and the candidate descends from the attempt base;
- the attempt base contains the original contract base;
- the attempt worktree HEAD and branch match and tracked files are clean;
- no part of `.loop/` is changed in the candidate;
- changed files are inside `paths` and outside `outOfScope`;
- existing test changes are listed in `testPolicy.allowedModifications`; `newTests: "forbidden"` blocks added tests and a deleted test needs `delete: "allowed"` plus the allowlist;
- newly introduced test `skip`/`only`/`todo` directives are rejected, including `xit`, `fit`, `xdescribe`, `fdescribe` and pytest skip markers;
- the contract hash has not changed since dispatch.

It then writes `.loop/candidates/F-001-a1.json`, records the attempt as `verifying`, creates and starts the evaluator with the literal SHA, comments on the implementer task and requests its completion.

A rejection exits nonzero and does not complete the task. The agent repairs the specific feedback and reruns the same command.

## Evaluator end command

The evaluator inspects the exact candidate and any manual/product checks, then runs:

```sh
node tools/agent-loop/bin/loop.mjs verdict \
  --feature F-001 --sha <candidate-sha> \
  --result pass|fail|contract_defect|error \
  --summary "Short explanation" \
  --notes <optional-file>
```

`verdict` must run from the base branch. It independently reruns every acceptance command in a fresh detached worktree and rejects the wrong task, wrong SHA or changed contract.

- **PASS**: fast-forward the base branch to the exact SHA, record the merge SHA and notify the planner.
- **FAIL**: create and start one fresh implementer attempt if budget remains. The default is **two total implementation attempts**. The retry itself is silent. A budget the planner deliberately raised is honoured here too, not only at dispatch.
- **CONTRACT_DEFECT**: record the defect and notify the planner. A contract defect is not an implementation attempt and does not count against the budget.
- **ERROR**: the verifier could not run, so the candidate was never judged. The same SHA is re-verified in a fresh evaluator task: no implementer is dispatched and no implementation attempt is spent. `maxVerifications` (default **2**) bounds the rounds per attempt; at the cap the outcome becomes a terminal error and the planner is told. Routine re-verification is silent, like a routine retry.

A claimed `pass` is downgraded to `fail` when an acceptance command fails or the tree is dirty. A verifier that cannot run at all (for example a broken worktree) is an `error`, never a `fail`, and it triggers re-verification rather than a new implementer.

Landing happens inside `verdict`; there is no separate landing task or planner merge step. If the base moved, the feature records an error instead of merging.

## Recovery

Every end command is safe to rerun. The ledger is written before an effect, and each rerun checks LobeHub's real state rather than trusting a memory of what was attempted.

- **Lost `task create` response.** Each task has a deterministic name, `<project>-<repo hash> / F-001 · evaluate · a1`, found again across every page of `lh task list --root` and reused instead of duplicated. The scope keeps two repositories sharing one LobeHub workspace from claiming each other's tasks.
- **A verifier that could not run.** The same candidate is re-verified in a new evaluator task (round `r2`, `r3`…), each with its own receipt. No implementer is dispatched and no implementation attempt is spent. A superseded round is inert: if its agent reruns the command it is told which round is current and does nothing.
- **`running` is not proof of dispatch.** LobeHub sets a task `running` before it triggers the agent, so a run-trigger failure leaves a `running` task with no agent. A task counts as dispatched only when `lh task topic list` shows an operation ID; otherwise the rerun triggers it.
- **A next task that died.** A task that `failed` or was `canceled` after dispatch is never silently restarted. The command stops with an error for the planner.
- **Lost `task complete` response.** A caller that is already completed is accepted when the ledger already holds the work this command performs, so a rerun finishes the remaining bookkeeping.
- **Lost notification.** The planner is woken with `lh notify`, and the "already notified" marker is saved only after the send succeeds, so a failed send is retried. Delivery is at-least-once: a rare duplicate is preferred to silence.
- **Crash between landing and recording.** If the base branch is already at the candidate, acceptance is re-run at that SHA in the rerun; no receipt file is trusted on its own. A failure there becomes an error, never a retry on a base that already contains the rejected code.
- **Stale replays.** Replaying an older attempt's outcome while a later attempt is in flight is a no-op. The state machine only moves forward: `task create` resumes the live attempt and never rewinds to a finished one.
- **Blocked features.** `loop feature block F-001 --reason "..."` stops dispatch, submission, landing and the CLI-only `loop land`. `loop feature unblock F-001` restores the state the feature had.
- **Two commands at once.** Every command that can write the ledger runs under an exclusive `flock` on `.loop/locks/ledger.lock`, held for the whole command (`init` included). The second waits up to `LOOP_LOCK_WAIT_MS` (default 60s), then exits 4 with `another loop command is running for this repository (waited 60s); rerun when it finishes`. The kernel releases the lock when the process exits, so a crash leaves nothing to reclaim. Only `help`, `status` and `doctor` skip the lock — other read-only subcommands such as `contract <id>` still take it.
- **Contract defect.** Revise the contract, run `loop contract accept F-001`, then `loop task create F-001 --run`. Without `contract accept`, dispatch is refused so no attempt starts on the rejected contract.

## Durable handoffs

Every task handoff uses top-level tasks with no dependencies:

```text
create next task → record its ID → prove it dispatched → comment on caller → complete caller
```

The next task's ID is in the ledger before it can run, and the attempt is marked current before its implementer is dispatched, so an agent can never start ahead of the state that describes it. `.loop/handoffs.json` records each step. An unreadable ledger stops the command rather than risking a duplicate.

## Shared-state requirement

All three agents must use the same filesystem and git object database. No push, fetch, PR or receipt-document transport is needed. The main worktree's `.loop/` is authoritative:

```text
.loop/
  features.json                       feature/attempt ledger
  tasks.json                          attempt-to-task mapping
  handoffs.json                       durable handoff progress
  candidates/F-001-a1.json            computed candidate manifest
  evaluations/F-001-a1-<sha>.json    verdict receipt
  evaluations/F-001-a1-<sha>.log     acceptance output
  worktrees/                          attempt and verification worktrees
```

Task comments are short human-readable summaries, not the evidence store. Candidate/task bookkeeping must not be merged into a candidate.

## Contract example

```json
{
  "paths": ["src/audit/**"],
  "provides": ["Workspace-scoped audit entries"],
  "invariants": ["Non-members receive 404"],
  "acceptance": {
    "commands": ["npm test -- audit"],
    "manual": ["The audit page shows seeded entries to a workspace member"]
  },
  "testPolicy": {
    "allowedModifications": ["tests/existing-audit.test.ts"],
    "skipOrOnly": "forbidden"
  },
  "outOfScope": ["src/auth/**"]
}
```

An empty `paths` list rejects product changes; declare the intended scope explicitly. Manual observations are evaluator judgement and are identified separately from mechanical acceptance results.

## CLI-only verification

The original local commands remain available without LobeHub task handoffs:

```sh
node bin/loop.mjs verify F-001 --sha <sha> --json > receipt.json
node bin/loop.mjs land F-001 --sha <sha> --receipt receipt.json
```

`verify` exits `0` on pass, `2` on a failing command and `3` on an invalid dirty tree. `--strict-clean` rejects untracked artifacts too. `land` requires a passing receipt for the exact SHA and uses fast-forward-only merge.

`--receipt` and `--receipt-json` are trusted local input, not signatures. Never accept receipt JSON from untrusted user input, webhooks or PR comments.

## Permission boundary

The implementer and evaluator need `lh` access for their end commands to create/start tasks, comment and request completion. Plugin scopes are not OS security boundaries. Use a separate OS user or container if you need a hard privilege boundary.

## Tests

```sh
node --test test/end-commands.test.mjs test/handoff.test.mjs test/transport.test.mjs test/paging.test.mjs test/lock.test.mjs
sh test/smoke.sh
```

The end-to-end tests use real git repositories and worktrees with a fake `lh` that models the behaviours the loop depends on, rather than a happy-path stub: `task start` sets `running` *before* triggering a run and can be made to fail between the two, `task complete` is deferred rather than immediate, `task view` returns the real `parent` object, dispatch is proved by a task topic's operation ID, `task list` pages exactly like the real CLI (`--root`, `-L`, `--offset`, and the 500 limit cap), and notifications are recorded so "who woke the planner" is testable.

Each fault is injected once, so every recovery test is the same shape: crash, then the rerun must recover. Coverage: landing, retry and exhaustion, lost create/complete responses, a run trigger that never fired, ledger-before-dispatch ordering, a crash after the merge, verifier infrastructure errors, planner notification retry, scope and test-policy enforcement, the `.loop/` barrier, the subtask guard, blocked features, contract-defect recovery, a failed attempt that must stay finished, a stale verdict that must not rewind a live attempt, a failed or cancelled next task, two repositories sharing one workspace, a workspace larger than one page, the legacy `task comment`/`land` commands, and serialisation (two overlapping `submit`s producing one evaluator, and a command blocked by a held lock reporting the wait limit). The smoke test covers the CLI-only `verify`/`land` path.

## Limits

- One feature in flight; no parallel writers.
- The attempt budget is per feature. `loop feature extend F-00X --by <n> --reason "..."` grants more after a feature is `exhausted` or in `error`; the grant and its reason are recorded on the feature, and the global `maxAttempts` is untouched. `--by` is capped at 10 per call.
- Re-verification is bounded by `maxVerifications` (default 2 rounds per attempt). Setting it to `1` restores the older behaviour, where the first verifier error is terminal.
- Acceptance runs under `bash -o pipefail -e`. A failed stage or a failed command in a `;` list fails the check. SIGPIPE (141) is deliberately **not** treated as success by default, because it cannot be distinguished from a producer killed before its own failing exit. A command whose early-closing consumer is intended opts in on the record: `{"command": "… | head -1", "allowSigpipe": true}`. Both `verdict` and the legacy `verify` understand that form, and `loop contract --render` prints the command text.
- Acceptance commands run in the foreground. `wait` with no operands returns 0 whatever its jobs did, so a command that starts work in the background is not covered — write checks that finish before they return.
- `loop task create` always starts the task it dispatches; `--run` is accepted for compatibility and has no separate effect.
- The lock is an exclusive `flock` on `.loop/locks/ledger.lock`, held by the kernel for the whole command. It is released when the process dies, so a crash leaves nothing to reclaim and there is no stale-lock path to race. `flock` comes from util-linux; without it a locked command fails with a clear message rather than running unsynchronised. `LOOP_LOCK_WAIT_MS` (default 60s) bounds the wait; `verdict` holds the lock across the acceptance run, so an overlapping command fails at the limit rather than queueing. Killing only the wrapper process with `SIGKILL` leaves the command running with the lock held, so kill the process group.
- The evaluator is model-assisted for semantic and product judgement. Acceptance commands, scope enforcement and task transitions are deterministic.
- A rejected command gives feedback; it cannot force an agent to keep working. An agent that stops anyway leaves its top-level task paused. Rerunning the end command resumes it — including a task a human paused deliberately, so cancel a task that must stay stopped (`canceled` is terminal and never restarted).
- Planner notification is at-least-once, not exactly-once: if the send succeeds and the ledger write fails, the planner can be woken twice.
- The lock serialises the kit's own commands on one machine. It does not protect against something else editing `.loop/*.json` by hand.
- All agents share one filesystem and git object database. No distributed repositories, signing, merge queue or process/container isolation.
- `lh` and `git` calls have timeouts, but a hung agent run is not detected by the kit.
- An archived LobeHub task is not found by name, so its name would be created again. Do not archive tasks a loop still owns.
- Test-policy checks are lexical. They catch the common ways of disabling a test but cannot replace the evaluator's reading of the diff.
