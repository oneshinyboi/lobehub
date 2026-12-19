# 006 — Desktop render error on every message: `remark-cjk-friendly@2.3.5` turned mdast into a peer and broke the pnpm override

Status: accepted — 2026-12-19
Feature: F-009

## Context

Product-pass finding on v2.3.9-fork.3 (`2002057662`): every Markdown message in the desktop
app shows a Render Error `Expected a handler with the attention API` (thrown from
`mdast-util-to-markdown-cjk-friendly`'s `cjkFriendlyAttention`). Inspected the released
AppImage's renderer bundle (`core.asar` →
`dist/renderer/assets/initial-main_popup_runtime_highlight-dQMwSNK9.js`):

1. `@lobehub/ui`'s `useMarkdownRemarkPlugins` registers `remark-cjk-friendly` (full plugin –
   parse + serialize). On the serialize side it calls `cjkFriendlyToMarkdown()`, which wraps
   `defaultHandlers.emphasis` / `.strong` via `cjkFriendlyAttention` and requires the 2.2
   `attention` handler API (`handler.attention`).
2. The bundled `mdast-util-to-markdown` is **2.1.2** (old-style emphasis handler with
   `state.attentionEncodeSurroundingInfo`, no `.attention`), so the wrapper throws while the
   unified processor freezes — during React render, on every message.
3. The workspace overlay is not involved. Upstream's root `pnpm-workspace.yaml` pins
   `mdast-util-to-markdown: 2.1.2` globally (2.2's attention serialization is slow on long
   paragraphs) and relies on the selector override
   `mdast-util-to-markdown-cjk-friendly>mdast-util-to-markdown: ^2.2.0` to give the CJK
   extension a nested 2.2 copy.
4. On 2026-12-16 `remark-cjk-friendly@2.3.5` was published; its `mdast-util-to-markdown-cjk-friendly@1.0.3`
   moved `mdast-util-to-markdown` from a **dependency** to a **peer dependency**. pnpm's
   `pkg>dep` selector override only applies to dependencies, so the peer resolves to the
   global 2.1.2 pin (unmet `^2.1.3`) and no nested 2.2 copy is installed.
5. Both release build paths install with pnpm and resolve fresh (root `pnpm-lock.yaml` is
   gitignored, `resolutionMode: highest`): the desktop build
   (`.github/actions/desktop-build-setup` → `pnpm install --node-linker=hoisted`) and
   `Dockerfile` (`pnpm i`). Both therefore took 2.3.5 on the Dec 19 release. The local bun
   install (`bun.lock`: remark-cjk-friendly 2.3.4, mdast 2.2.6) never saw it, and neither
   did the Dec 15 build (`v2.3.9-fork.2`), which still resolved 2.3.4.

Reproduced in a minimal pnpm fixture: with the current overrides,
`pnpm install --node-linker=hoisted` (pnpm 10.33 and pnpm 12.4.1 — the CI version) installs
only `mdast-util-to-markdown@2.1.2`, and
`unified().use(remarkCjkFriendly).freeze()` throws `Expected a handler with the attention
API`. Adding `remark-cjk-friendly: 2.3.4` to the overrides restores
`remark-cjk-friendly@2.3.4` → `mdast-util-to-markdown-cjk-friendly@1.0.2` (dependency
`^2.1.3`) → selector override applies → nested `mdast-util-to-markdown@2.2.6` while the
root stays 2.1.2; `freeze()` succeeds and `toMarkdownExtensions` has the handler entry.

## Decision

F-009 pins `remark-cjk-friendly: 2.3.4` in the root `pnpm-workspace.yaml` overrides next to
the existing mdast pins, with a comment tying it to the 2.3.5 peer change; the 2.1.2 pin
and the selector override stay untouched. A regression test under
`selfhosted/__tests__/desktopMarkdownResolution.test.ts` recreates the pnpm resolution in a
temp fixture from the repo's own overrides and root `package.json` ranges, then asserts
`unified().use(remarkCjkFriendly).freeze()` succeeds (throws on the base).
`pnpm-workspace.yaml` is recorded in `docs/selfhosted/SELFHOSTED.md` (inventory 42 → 43).

## Consequences

- Desktop and Docker builds from `main` resolve the working graph again: root 2.1.2 +
  nested 2.2.6 for the CJK extension (same shape as before 2026-12-16 and as `bun.lock`).
- A new release (`2.3.9-fork.4`) must be cut and deployed; the fork.3 AppImage and image
  stay broken.
- `pnpm-workspace.yaml` joins the upstream touched list: a rebase re-checks this one
  override block.
- The regression test needs network and pnpm (it installs ~50 small packages into a temp
  dir).

## Alternatives

- Drop the `mdast-util-to-markdown: 2.1.2` pin everywhere (global 2.2.6): works, but
  reverts upstream's performance pin.
- Pin `mdast-util-to-markdown-cjk-friendly: 1.0.2` instead: also works (probed), but
  conflicts with `remark-cjk-friendly@2.3.5` asking exactly for 1.0.3; pinning higher up
  the chain is cleaner and matches `bun.lock`.
- Patch `@lobehub/ui` to use `remark-cjk-friendly/parseOnly` via pnpm patchedDependencies:
  removes the stringify side entirely but adds a patch file and diverges from bun.
- Wait for upstream to repair the override: our releases cannot wait on upstream timing.

## Revisit if

- Upstream drops the 2.1.2 pin or fixes the selector override for peer dependencies; then
  remove the `remark-cjk-friendly` pin and keep the test.
- `remark-cjk-friendly@2.3.4` gets a security advisory or a needed fix in a release whose
  packaging again supports the selector override.
