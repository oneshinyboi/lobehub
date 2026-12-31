# 031 — Extending MyGo where LobeHub needs more: patch-queue fork, UI work in lobe-mygo

Status: superseded by 032 (the user's fork target was lobe-mygo, not MyGo; the MyGo-core
rule in §6 is carried forward)
Date: 2026-12-31
Relates to: 030 (native foundation), 032 (lobe-mygo fork), design/ui-parity-mygo.md

## Context

User ask: "what if we make our own fork of mygo and extend it as needed, comparing ui
against the electron app since it has some gaps".

Decision 030 picked MyGo 1.0-beta + lobe-mygo for `apps/desktop-mygo`. The open question is
how to cover the UI gaps the Electron renderer has against that stack, and whether a fork
of MyGo is the mechanism.

Measured 2026-12-30/31 (sources: design/ui-parity-mygo.md; clones `~/work/mygo`,
`~/work/lobe-mygo`):

- MyGo (`github.com/egoist/mygo`, MIT) is a large, fast-moving framework: ~640k lines of
  non-test Go in 1,805 files (+2,021 test files) in one module. `ui` core 114k lines
  (254 files) plus subpackages (editor 30k, markdown 12.6k, richtext 12.1k, video 7.1k,
  syntax 3k, chart 2.4k, command, shader); platform backends darwin 23k / linux 26k /
  windows 32k / web 3.6k; GPU renderers + raster + scene 73k; text 20.5k; 28 plugin dirs.
  Created 2026-09-26; 9,152 stars; 695 forks; 193 open issues/PRs; 273 contributors (API);
  PR numbering past #5036; last 300 commits from ~20 authors (EGOIST 75 first).
  Release line: v0.10.0 (Nov 17) -> v0.11.1 (Dec 2) -> v1.0.0-beta.1 (Dec 7, the
  retained/signal rewrite) -> v1.0.0-beta.19 (Dec 29); HEAD 2026-12-31 `cae431d`.
  Hard rules: CGO_ENABLED=0 + purego, binary-size budgets in CI, main-thread contract,
  GUI tests on all desktops.
- `lobe-mygo` (github.com/lobehub/lobe-mygo, MIT, 344 stars, last commit 2026-12-04
  `301314e`) is pinned to `github.com/egoist/mygo v0.10.0`, i.e. the pre-1.0 immediate
  API (`func Button(c *ui.Context, label string, p ButtonProps) ui.Element`). It has 70
  catalog components (13.3k non-test lines excluding 9.2k generated Lucide icons). An
  open PR (#13, since Dec 14, community) migrates it to v1.0.0-beta.13; not merged.
- UI comparison (design/ui-parity-mygo.md): the Electron renderer imports 222 distinct
  `@lobehub/ui` symbols in 3,578 of 8,603 source files (9,660 import sites; top 10 = 70%,
  top 30 = 89%, top 50 = 95%). All 30 most-used symbols have a MyGo 1.0 `ui` widget or a
  direct composition today. MyGo 1.0 documents ~68 widgets plus editor/diff, richtext,
  markdown, chart and command subpackages. The genuine framework-level gaps reduce to a
  short list (math typesetting, Mermaid renderer, emoji assets, shape drop-shadow); the
  large remainder is the Lobe design layer (lobe-mygo) and app surfaces (parity ledger).
- Go module mechanics: a replacement module's `module` directive must match the module
  path it replaces (go.dev/ref/mod, replace). A fork keeps `module github.com/egoist/mygo`
  and consumers pin it with
  `replace github.com/egoist/mygo => github.com/oneshinyboi/mygo <tag-or-sha>`.
  Code outside the module cannot import `github.com/egoist/mygo/internal/...` (the `glass`
  plugin works only because it lives inside the module). Anything that needs
  `internal/scene`, `internal/gpu` or `internal/platform` must live inside a fork;
  anything on `ui`, `style`, `ui/shader`, `Material`, `TextClient`, `Draw` runs outside.

## Decision

Fork as a patch queue, not as a product. The fork is an escape hatch; the Lobe UI work
belongs in lobe-mygo.

1. Do not hard-fork MyGo: no module path change, no parallel widget set, no fork-only
   redesign of the framework.
2. Create `github.com/oneshinyboi/mygo` as a mirror of upstream tags and `main`, keeping
   `module github.com/egoist/mygo`. Patches live in `lobe/<topic>` branches cut from an
   upstream tag; each is opened upstream as a PR the same week; when merged, drop the
   branch and the replace pin.
3. Consume the fork only through a `replace` in the app's go.mod (and in the UI layer's
   test builds when needed):
   `replace github.com/egoist/mygo => github.com/oneshinyboi/mygo <tag-or-sha>`.
4. Budget: at most ~10 patches / ~2,000 lines of carried diff; monthly re-check drops
   merged patches and re-bases the rest onto the newest tag.
5. Everything that does not need mygo internals goes into the Lobe UI layer (lobe-mygo,
   forked to `github.com/oneshinyboi/lobe-mygo` if PR #13 is not merged when we need it),
   built on MyGo 1.0's public API: `ui` widgets, headless bases, `Element.Draw`/`Painter`,
   `ui/shader`, `Material`, `TextClient`, `Placer`. First job there: finish/absorb the port
   from the v0.10 API to MyGo 1.0 and drop hand-built widgets MyGo 1.0 now ships (Table,
   Tree, CodeEditor, CodeDiff, Markdown, Chart, Command, RichText).
6. Engine/platform gaps (renderer effects, per-OS backend behaviour, IME, a11y, WebKitGTK
   Page API): check current upstream HEAD first (it moves daily), open an upstream PR
   second, carry a fork patch only while the PR is open or refused.
7. App-level surfaces (A2UI renderer, 47 tool renderers, chat composer plugins over
   `ui/richtext`, settings pages) are parity-ledger items of decision 030, not framework
   gaps.

## Consequences

- We own ~13k lines of the Lobe UI layer (plus app code), not 640k lines of framework and
  its cross-platform CI, release and npm pipeline.
- Upstream stays the default home of fixes; the fork carries a handful of patches.
- API churn (19 betas in 22 days) is absorbed by pinning tags; upgrading is its own
  feature (030).
- If upstream refuses or ignores a needed patch, the fork branch is available without a
  new decision.

## Revisit if

- Upstream stops accepting PRs, or goes > 90 days without merging a Lobe-needed patch, or
  the carried diff stays over budget for a quarter.
- A distinguishing capability only a hard fork can provide becomes central to the product.
