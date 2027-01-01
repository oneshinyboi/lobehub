# UI parity gate — how the native UI stays accurate to LobeHub

Companion to decision 034. Every rule here is project-level; the loop kit stays neutral.

## 1. The oracle

The canonical reference is **LobeHub itself**, two forms:

- **Live capture** — the LobeHub app running from this repo's source: the desktop build
  (`apps/desktop`, isolated profile copy, headless desk, its own CDP port, as in
  `.loop/audits/A-001.md`) or the web app at the same viewport. Screenshots plus DOM /
  accessibility structure, taken in the same desk as the native run (sequentially — see §4).
- **Source at the same commit** — for what a capture cannot show: hover/focus/disabled states,
  what a click does, ordering, persistence, loading/error paths, data sources
  (`src/features/…`, `src/routes/…`, `apps/desktop/src/…`, `node_modules/@lobehub/ui`,
  `apps/server/…`, `packages/database/…`).

Rule of precedence: **the live capture wins over a source reading** when the two disagree; the
source is only used for what a capture cannot show. If neither was looked at, the claim is not
made.

## 2. The structure map — the baseline every contract cites

`.loop/design/ui-structure-map.md` holds the canonical shell structure, one tree per route
family, with the source paths that render each level:

- window chrome: `TitleBar` (NavigationBar + TabBar, height `TITLE_BAR_HEIGHT`) across the top;
- nav panel: one left panel (`NavPanelShell` → `NavPanel`) whose content = the `navKey` the
  active route registers (`NavPanelPortal`; `resolveNavPanelKey`: `/` → `home` →
  `HomeSidebar`, `/agent/:id` → `agent` → `AgentSidebar`, settings → `settings`, …);
- content: the route layout's own column (chat: conversation header → messages → composer, with
  the working panel on the right).

The map also names, per list, its **data source** (store selector → procedure → server table).

Every UI contract cites the map entry for its screen; a screen missing from the map is added
before the contract is written. The map is produced and kept current by the structural audits
(§6) — the first one (A-002) builds it and diffs the native shell against it.

## 3. Contract rules (planner) — before `agent-loop feature add`

For a UI feature, the contract is not written until all of these are true:

1. **Structure read.** The screen's canonical tree is read from LobeHub's source (and, where it
   exists, from the capture or the map) — the *container* the element lives in, not only the
   element. Quoted, with file paths, into `goalRef`.
2. **Data source read for every list or counter.** Selector → procedure → server model; the
   values (types filter, limit, ordering) quoted. A "group called X" claim is only made after
   reading what X renders.
3. **Structure in `provides`.** `provides` describes the screen as LobeHub renders it —
   what sits where (title bar → nav panel → content → header → columns) — and the feature's
   change within that. A sentence written from the native frame ("the conversations column's
   heading…", "the chat view's header…") is refused.
4. **Parity manual check.** `acceptance.manual` names the parity comparison: the state(s) and
   viewport to capture, and the reference to compare against; the evaluator turns it into a
   real comparison (§4).
5. **No building inside a known-wrong container.** If the structure map or the parity-debt
   ledger (PD-nn, S1) marks the target container divergent, the feature either fixes that
   structure (fold it in) or is not dispatched.
6. **Self-check before `task create`** — the contract answers yes to: *does every UI claim
   cite the LobeHub file/line or a capture I actually read this session?* If no — Explore (or
   read), not Deliver.

## 4. Evaluation — the parity statement

Every UI evaluation ends with a **parity statement** in the verdict notes:

- what was compared: the reference capture (desktop/web) at named states and viewport, and/or
  source quotes per element;
- divergences found: any place the candidate differs from LobeHub's structure, wording, icons
  or flow — **even where the contract asked for it**.

Outcomes:

- contract satisfied but divergence from the oracle → **fail** (with the divergence named);
- the contract itself asks for something LobeHub does not do → **contract_defect**;
- the reference could not be run and the check is structure-level → say so explicitly in the
  parity statement; a structure claim verified only by source is a limitation to record.

One-copy resolution (repo-notes "Eval runs"): the **native** copies are one at a time, ever.
The **reference** LobeHub app is not an instrumented native copy: capture it
sequentially — start reference → capture → close it (CDP `Browser.close`) → start the
candidate → capture → close it. Never two instrumented copies alive at once.

The parity rules also live in the live evaluator prompt (project addendum), not only here.

## 5. Parity-debt ledger

Findings that are not fixed immediately are tracked here (and summarised in the app plan
doc): id, severity, oracle reference, state.

- **S1 — structure / layout** (what sits where, how many columns, which panel is the sidebar,
  which bar holds the tabs). Blocks new features (rule 5).
- **S2 — data source / content** (what a list shows, where the rows come from, counts,
  ordering rules).
- **S3 — visual detail** (spacing, icon choice, colour, radius).

| id | sev | finding | oracle | state |
|----|-----|---------|--------|-------|
| PD-01 | S1 | Sidebar Recents lists agents | LobeHub `src/features/Home/Recents` → `homeRecentSelectors` → recents types `'sidebar'` → `recent.getAll` → `['topic','document']` (chats + pages) | open |
| PD-02 | S1 | Topic header above the tab strip; strip inside the content column | `src/routes/(main)/_layout/index.desktop.tsx` (TitleBar with TabBar above NavPanelShell + TabHost); `agent/(chat)/_layout` header inside the content | open |
| PD-03 | S1 | Two left columns: shell sidebar + 240 DIP conversations column | one `NavPanel` (`NavPanelPortal` navKey; `/agent/:id` → `AgentSidebar`), no conversations column | open |

## 6. Audits

- **Structural audit (A-002, first):** build `ui-structure-map.md` from LobeHub source + a
  live capture; diff the native shell against it; every divergence becomes a PD item.
- **Cadence:** re-audit after every 3 UI landings or any change that touches the shell
  structure (title bar, nav panel, route layouts).
- An audit finding is never left as a coverage note: it becomes a PD item with a severity, and
  S1 items block feature dispatch.
- **Audit scope is structural first:** layout trees, panels, bars, data sources; visual-polish
  differences only after the structure matches.

## 7. Reference capture recipe (desktop, headless)

Same harness as A-001: LobeHub desktop built from this repo, isolated profile copy, its own
CDP port, inside a headless cage desk (`apps/desktop/scripts/perf/README.md`), viewport
matching the native window; screenshots + accessibility/DOM snapshots into `/tmp/…`; close the
reference before starting the native candidate. Never the user's running LobeHub window
(device gateway, port 9333).
