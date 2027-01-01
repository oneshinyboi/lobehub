# Reading list — documents the Loop Planner reads after a context reset

The planner prompt (`agents/planner.md` in the agent-loop-kit) says: after a context reset, read this file and the documents it names, before dispatching a contract, revising one, or answering.

## 1. Agent documents (Documents tool, agent scope)

Resolve titles with `listDocuments` (`titleContains`) and read with `readDocument`:

- **Programme hub** — title contains "programme hub": "LobeHub native desktop (MyGo) — programme hub" (standing rules, state, lessons)
  - its sub-documents — `listDocuments(parentId: <hub id>)` — one "… — plan & remaining features" per loop:
    - "lobehub (app repo) — plan & remaining features"
    - "lobe-mygo-fork — plan & remaining features"
    - "mygo-fork — plan & remaining features"
- Other programmes of this agent: "Desktop performance programme — plan & remaining features"
- Any document whose `updatedAt` is newer than the snapshot.

## 2. Repo files (this repository)

- `.loop/spec.md` — the outcome spec; starts with `## Origin (user story)` — the ask that started the programme and the user's ground rules
- `.loop/repo-notes.md` — ground rules, gotchas (source of the addenda on the live implementer/evaluator prompts)
- `.loop/features.json` — in-flight feature, state, attempt base
- the in-flight contract `.loop/contracts/F-0xx.json` (+ `.md`)
- newest `.loop/audits/A-0NN.md`
- `.loop/design/ui-parity-gate.md` — the UI parity gate (decision 034): oracle rules, contract rules, parity statement, PD ledger
- `.loop/design/ui-structure-map.md` — the canonical LobeHub shell structure (once audit A-002 builds it)
- `.loop/decisions/`, `.loop/design/`

## 3. Commands

- `git log --oneline -1`, `git worktree list`
- `agent-loop status`, `agent-loop sessions <feature>`, `agent-loop audit list`

## Notes

Free-form: anything else the planner should know after a reset.
