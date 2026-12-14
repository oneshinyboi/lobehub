---
name: Setting up feature tasks with an evaluator
description: Use when the planner is turning a request into a feature plan and dispatching one feature at a time to an implementer, with an independent evaluator and deterministic end-command handoffs. Covers contracts, attempt worktrees, task callbacks and failure routing.
---

# Setting up feature tasks with an evaluator

## When to use

Use for a change larger than one sitting, or when the user explicitly asks for a feature plan. For a trivial edit, one agent and one commit are cheaper.

## The shape

- **Planner** owns intent: spec, feature list, contracts, initial dispatch and product decisions.
- **Implementer** owns one attempt: one base, branch, worktree and candidate SHA. Its required exit is `loop submit`.
- **Evaluator** owns the verdict on that exact SHA. Its required exit is `loop verdict`.

A successful end command starts the next top-level task and only then requests completion of the current one. A rejected command returns feedback without completing the task. No LobeHub verify gate, task dependency, parent feature task or contract-review task is used.

Two implementation attempts are allowed by default; `loop feature extend` can grant more, on the record. An evaluator FAIL starts a fresh implementer attempt while budget remains; it does not wake the planner for a routine retry. PASS lands and wakes the planner. Contract defects, infrastructure errors and exhaustion also wake the planner.

## Bootstrap a repository

Run once per repository, before the first feature:

```sh
git clone <repo-url> ~/work/<repo-name>
cd ~/work/<repo-name>
git clone --depth 1 https://forgejo.veryshiny.net/oneshinyboi/agent-loop-kit.git /tmp/agent-loop-kit
sh /tmp/agent-loop-kit/bootstrap.sh "$PWD" --project "<project>" \
  --planner "<planner id>" --implementer "<implementer id>" --evaluator "<evaluator id>"
```

The bootstrap vendors the kit, initializes `.loop/`, writes agent IDs and records the planner's current topic when available. All agents must share the same filesystem and git object database. Do not ask the user for agent IDs, task IDs or permission to execute normal setup.

## Ask versus infer

Infer the spec, feature split, paths, acceptance commands and setup from the repository. Ask the user only for a product outcome, constraints/non-goals or acceptance criteria that the repository cannot supply.

## Procedure

1. Write the one-page outcome, users, constraints and non-goals in `.loop/spec.md`.
2. Run `loop feature add "Title" --description "..."`.
3. Fill `.loop/contracts/F-00X.json`:
   - `paths`: where product changes may land;
   - `provides` and `invariants`: promised behavior;
   - `acceptance.commands`: mechanical pass/fail checks;
   - `acceptance.manual`: product observations requiring evaluator judgement;
   - `testPolicy.allowedModifications`: exact existing test paths approved for change;
   - `outOfScope`: excluded paths.
4. Run `loop contract F-00X --render` and commit the contract.
5. Run `loop task create F-00X --run`. It provisions `.loop/worktrees/F-00X-a1/`, creates the implementer task and starts it. No further dispatch is needed from the planner while the chain is healthy. The command is safe to rerun: it resumes the one live attempt and reuses the task it already created. It never rewinds to a finished attempt, and it refuses once the budget is spent.
6. Wait for a planner notification. Do not poll the implementer, create an evaluator yourself, set a verify gate, publish a receipt document or run `loop land`. A routine FAIL retry and a routine re-verification are silent; only a terminal outcome notifies you.
7. Route the notification:
   - **PASS**: read the candidate and merge SHAs in `features.json`, report evidence and start the next ready feature.
   - **Exhausted FAIL**: the default is two attempts. Either present the receipt and a proposed re-scope, or — if the work is still wanted and the failures are understood — grant more with `loop feature extend F-00X --by <n> --reason "..."` and dispatch again. The grant is per feature and recorded; do not raise `maxAttempts` in config.
   - **CONTRACT_DEFECT**: revise the contract and commit it, run `loop contract accept F-00X`, then `loop task create F-00X --run`. The new attempt uses the revised contract. A contract defect is not an implementation attempt, so it does not count against the budget, and `task create` is refused until the revision is accepted.
   - **ERROR / moved base**: an `ERROR` means the verifier could not run, so the candidate was never judged. It is re-verified in the same attempt without spending an implementation attempt, up to `maxVerifications` rounds (default 2); you are notified only at the cap. Then repair the environment and, if the budget allows, `loop task create F-00X --run` to spend the next implementation attempt. A moved base needs a deliberate rebase; do not bypass verification.

To hold a feature, run `loop feature block F-00X --reason "..."`. A blocked feature cannot be dispatched, submitted or landed. Lift it with `loop feature unblock F-00X`.

## What the commands enforce

`loop submit --feature F-00X --base <sha> --head <sha>` checks task identity, contract hash, ancestry, clean tracked state, the `.loop/` barrier, changed-file scope, out-of-scope exclusions, test policy (added, modified and deleted tests) and newly introduced test `skip`/`only`/`todo` directives. It computes the manifest from git rather than trusting the agent.

`loop verdict --feature F-00X --sha <sha> --result pass|fail|contract_defect|error --summary "..." [--notes <file>]` independently reruns every acceptance command in a detached worktree. A claimed PASS cannot override a failed command, and a verifier that cannot run is an ERROR rather than a FAIL. Only a passing exact SHA can fast-forward the base branch.

Both commands are safe to rerun. The ledger is written before each effect, and a rerun checks LobeHub's real state rather than trusting a memory of what was attempted. A `running` task is not assumed to be running an agent: dispatch is confirmed from the task's topics. If a command fails, rerun it; it resumes rather than duplicating work. The state only moves forward: replaying an older attempt's outcome while a later one is in flight does nothing.

Overlapping invocations are serialized by an exclusive `flock` on `.loop/locks/ledger.lock`, held by the kernel for the whole command and released when the process dies — so a crash leaves no stale lock to reclaim. A second command waits up to `LOOP_LOCK_WAIT_MS` (60s) and then reports that another command is running.

A notification that fails to send is retried on the next run. If a task the loop dispatched has `failed` or been cancelled, the command stops and reports it rather than restarting it; decide whether to re-dispatch, and treat a repeated failure of the verifier itself as an environment problem, not an implementation one.

## Artifacts

The main worktree's `.loop/` is authoritative:

- `features.json`: feature and attempt state, task IDs, candidate and merge SHAs;
- `tasks.json`: feature-attempt-to-task mapping;
- `handoffs.json`: durable create/start/comment/complete progress;
- `candidates/F-00X-aN.json`: computed candidate manifest;
- `evaluations/F-00X-aN-<sha>.json` and `.log`: mechanical verdict evidence;
- `worktrees/`: attempt and verification worktrees.

Do not commit candidate/task bookkeeping into a candidate. Do not use task comments as a substitute for a receipt.

## Planner prohibitions

- No implementation edits.
- No merging or landing outside `loop verdict`.
- No verify gate, automatic same-task repair or task dependencies.
- No contract-review task in this flow.
- Two implementation attempts by default; `loop feature extend` may grant more, recorded with a reason.
- No parallel implementers or second candidate.
- No separate receipt publish/fetch transport.
