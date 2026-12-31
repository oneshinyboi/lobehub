# 032 — Fork lobe-mygo as our Lobe UI layer on MyGo 1.0

Status: proposed
Date: 2026-12-31
Supersedes: 031 (the fork the user had in mind was lobe-mygo, not MyGo). The MyGo-core rule
from 031 §6 is kept: MyGo stays upstream, with a `replace` patch only while an upstream PR
is open or refused.
Relates to: 030 (native foundation), design/ui-parity-mygo.md

## Context

The user's earlier question — "make our own fork … extend it as needed, comparing ui against
the electron app since it has some gaps" — was about **lobe-mygo**, the Lobe UI kit for
MyGo native UI (github.com/lobehub/lobe-mygo), not the MyGo framework.

What lobe-mygo is today (measured 2026-12-31):

- MIT (Copyright 2026 LobeHub), 344 stars, 19 forks, one branch (main), last commit
  2026-12-04 `301314e`. 14 packages (action, choice, code, display, feedback, field, form,
  layout, markdown, motion, nav, overlay, theme, lucide + internal l10n); 70 catalog
  components; 13,278 non-test lines of Go excluding 9,211 generated Lucide icons (100
  non-test files); a docs site with wasm demos.
- Theme tokens generated from `@lobehub/ui` 6.15.2; the Electron app uses `@lobehub/ui`
  6.29.2 (2 minor releases of drift).
- Pinned to `github.com/egoist/mygo v0.10.0` — the **pre-1.0 immediate-mode** UI API
  (`func Button(c *ui.Context, …)`). MyGo 1.0 (v1.0.0-beta.1, 2026-12-07) replaced that
  with the retained/signal engine (`ui` v1.0.0-beta.19, 2026-12-29).
- An open community PR #13 (Dormxb, 2026-12-14, updated 2026-12-30, mergeable) ports the
  kit to v1.0.0-beta.13: 406 files, +10,415 / −8,659, 23 commits, using
  `go tool mygo migrate-ui`; it also adopts 1.0 features (`glass.Blur` etc.). Not merged.
  Upstream has had no commit since Dec 4.
- UI comparison against the Electron renderer (design/ui-parity-mygo.md): the app imports
  `@lobehub/ui` 6.29.2 in 3,578 of 8,603 files (222 symbols, 9,660 import sites; top 30
  symbols = 89%). `@lobehub/ui` `es/` has ~127 component dirs; lobe-mygo's catalog has 70
  components; 58 names have no lobe-mygo counterpart — ~35 are real components/wrappers
  (table, pro-table, tree, code-editor, code-diff, collapsible, combobox, carousel, video,
  html-preview, image-gallery, image-grid, anchor, toc, descriptions, statistic,
  button-group, chip-select, animated-number, diff-stat, file-type-icon, emoji-picker,
  fluent-emoji, math-formula, mermaid, scroll-shadow, progressive-blur, mask-shadow, …),
  the rest are business composites (entity/event/profile/receipt/recipe/weather cards) and
  providers. Many wrappers sit on MyGo 1.0 widgets that already ship (table, tree,
  editor+diff, markdown, combobox, collapsible, video, WebView).
- Its TODO.md (audited 2026-11-08 against Lobe UI) lists the prop-level gaps, and its
  "blocked on mygo" items are mostly stale: MyGo 1.0 now has glass, masks, shapers and
  the editor/markdown/chart subpackages.

## Decision

Fork lobe-mygo and make the fork our Lobe UI layer on MyGo 1.0.

1. Create `github.com/oneshinyboi/lobe-mygo` from `lobehub/lobe-mygo` with history intact
   and upstream as a second remote. Keep the upstream module path
   (`module github.com/lobehub/lobe-mygo`) in the fork, so diffs stay upstreamable and
   app go.mod pins the fork with
   `replace github.com/lobehub/lobe-mygo => github.com/oneshinyboi/lobe-mygo <tag|sha>`.
   (Switching to our own module path is a mechanical import rewrite if we later stop
   sending PRs.)
2. Base the fork on MyGo v1.0.0-beta.19, not v0.10.0. Start from upstream main plus PR #13
   (review, then move beta.13 -> beta.19) or port fresh; own the result. Pin the MyGo tag
   in go.mod.
3. Rebase on MyGo 1.0 widgets: wrap MyGo's own `ui`, `ui/editor`, `ui/markdown`,
   `ui/richtext`, `ui/chart`, `ui/command`, `ui/syntax`; delete hand-rolled duplicates
   (Table, Tree, CodeEditor, CodeDiff, Markdown, Chart, Command) instead of porting them.
4. Drive the work by a UI parity ledger against the Electron app, not by the TODO alone:
   (a) regenerate component inventory from `node_modules/@lobehub/ui/es` vs the fork's
   catalog in a script so each `@lobehub/ui` bump shows what moved; (b) prop/behaviour
   parity per component from TODO.md; (c) regenerate theme tokens from `@lobehub/ui`
   6.29.2.
5. Order of work: (a) the v1.0 port of the 70 existing components; (b) P1 prop gaps from
   TODO.md (Button loading/icon/danger/block/shape, Input allowClear/onPressEnter, Select
   search/multiple/tags/allowClear, Checkbox.Group, Switch loading, SliderWithInput, Modal
   confirmLoading/confirm helpers, Popover hover, Form.List, DatePicker range/typing,
   Upload, ...); (c) missing wrappers the app actually uses first (the 222-symbol list;
   top 30 = 89% are already MyGo-covered); (d) renderers and Lobe composites (MathFormula,
   Mermaid, EmojiPicker/FluentEmoji, HtmlPreview over ui.WebView); (e) the long tail.
6. Sync policy: `lobehub/lobe-mygo` stays a remote; cherry-pick upstream fixes; send
   generic fixes back as PRs (PR #13 included, if it is not merged first). The fork is the
   source of truth for our app.
7. MyGo core stays upstream-first (carried from 031): check HEAD, open an upstream PR, and
   carry a `replace` patch only while the PR is open or refused.

## Consequences

- We own ~13k lines of UI layer plus what we add, instead of waiting for an open PR to
  land; the 1.0 port and the extension work proceed at app speed.
- The fork tracks a moving MyGo beta: pin tags, upgrade as its own feature, re-run the
  kit's `ui.Tester` tests and the app's parity smoke after upgrades.
- App-level surfaces (A2UI renderer, 47 tool renderers, chat composer plugin set over
  `ui/richtext`, settings pages) stay decision-030 parity-ledger items, not lobe-mygo
  components.
- If upstream merges a v1.0 port and resumes maintenance, re-base on it and keep the fork
  for Lobe-app-specific additions.

## Revisit if

- Upstream lobe-mygo merges a v1.0 port and becomes active: re-base the fork and send our
  additions upstream.
- MyGo 1.0 stabilises and its widgets subsume whole components: drop the wrappers.
