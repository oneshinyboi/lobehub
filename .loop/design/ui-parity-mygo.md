# Design — UI parity: the Electron renderer vs MyGo 1.0 + lobe-mygo

Companion to decisions 030 (foundation), 031 (MyGo-core policy) and 032 (lobe-mygo fork).
Measured 2026-12-30/31 on this checkout, `~/work/mygo` (HEAD `cae431d`, v1.0.0-beta.19)
and `~/work/lobe-mygo` (HEAD `301314e`).

## 1. What the Electron renderer draws with

| Library | What it is | Measured use in `src` (non-test) |
| --- | --- | --- |
| `@lobehub/ui` 6.29.2 | Lobe's component library on Base UI 1.9 + StyleX + tanstack table/virtual + motion + lucide-react | 3,578 of 8,603 TS/TSX files import it; 222 distinct symbols; 9,660 import sites; top 10 = 70%, top 30 = 89%, top 50 = 95% |
| `@lobehub/editor` 7.3.2 (Lexical 0.42) | rich text engine: kernel, react, codemirror, headless | 141 files; 29 plugin dirs: mention, slash, codeblock, codemirror-block, content-blocks, file, upload, chart, math, table, video, collapsible, footnote, link, list, markdown, toolbar, inode, litexml, yjs ... |
| `@lobehub/charts` 6.3.1 | recharts-based charts | 20 files (Area, Bar, BarList, Donut, Funnel, Gauge, Heatmap, Candlestick, Composed, Scatter, ...) |
| `@lobehub/a2ui` 1.11.1 | A2UI surfaces rendered with `@lobehub/ui` | 5 files |
| `@lobehub/icons`, `@lobehub/fluent-emoji` | brand/provider icons, animated emoji | 74 files, 14 files |
| `@lobehub/streamdown` + react-markdown + remark/rehype | streaming Markdown; KaTeX 0.19.1; Mermaid through pele 1.13 (SVG) | Markdown used in 76 files |
| shiki 4.6, `@pierre/diffs` 1.7, `@pierre/highlights` | syntax highlighting, diffs | through `@lobehub/ui` Highlighter / CodeDiff |
| `@xterm/xterm` 5.5, `@dnd-kit`, motion 14 | terminal, drag & drop, animation | 3, 9, 34 files |

Top `@lobehub/ui` symbols by import count: Flexbox 2,001 · Text 1,152 · Icon 1,026 ·
Button 801 · ActionIcon 509 · Tag 301 · Tooltip 287 · Center 263 · Block 260 ·
DropdownMenu 199 · Input 191 · Skeleton 144 · Empty 142 · Spin 139 · Select 131 ·
Avatar 117 · Alert 101 · Form 100 · Popover 85 · TextArea 83 · Markdown 76 · Switch 75 ·
Tabs 70 · Divider 62 · Segmented 52 · Checkbox 50 · SearchBar 48 · Accordion 45 ·
ModalFooter 45 · Grid 37 · Highlighter 37.

## 2. What MyGo 1.0 ships

`github.com/egoist/mygo`, v1.0.0-beta.19 (2026-12-29; HEAD 2026-12-31): ~640k non-test
lines of Go in 1,805 files + 2,021 test files, one module, no cgo.

- `ui` core: 114,030 lines in 254 files; 95 docs in `docs/ui` (~68 widgets + 27 guides).
- Subpackages: `ui/editor` 30,054 (Zed-like code editor, virtualized: multi-caret,
  folding, completions, diagnostics, hovers, inlay hints, LSP and tree-sitter hooks, diff
  viewer); `ui/richtext` 12,100 (formats, links, headings, lists, tasks, tables, code
  blocks, alignment, images, custom blocks, markdown shortcuts, rich paste, undo);
  `ui/markdown` 12,620 (CommonMark + GFM, footnotes, alerts, tables, streaming reveal,
  hooks: `Code` per language, `Options.Math` / `InlineMath`, `Options.HTML`);
  `ui/video` 7,111; `ui/syntax` 2,958; `ui/chart` 2,352 (scales, axes, marks, selection,
  downsampling, animation); `ui/command` 455; `ui/shader` 1,012 (GPU shaders in Go syntax,
  Metal/D3D11/Vulkan/GL/WebGL + CPU twin).
- Widgets (docs/ui): accordion, alert-dialog, autocomplete, avatar, badge, breadcrumbs,
  button, calendar, checkbox, code-editor, collapsible, color-picker, combobox,
  command-palette, context-menu, date-input, date-range, decimal-input, dialog,
  diff-viewer, editable-text, find-bar, form, grid, grid-view, history-buttons, icon,
  image, link, list, markdown, menu-button, meter, number-input, one-time-code-input,
  outline, popover, preview-card, progress, radio, range-slider, rating, scroll,
  scrub-area, search-field, segmented, select, shortcut-recorder, sidebar, slider,
  spinner, split-button, split, stepper, switch, table, tabs, text-input, time-input,
  toast, toggle, token-field, toolbar, tooltip, tree, video, web-view.
- Backends: darwin 22,938, linux 26,132, windows 32,106, web 3,553; text shaping 20,529;
  GPU renderers + raster + scene 73,224.
- Core services: tray, menus, dialogs, notifications, clipboard, global shortcuts (XDG
  portal on Linux), deep links, single instance, file chooser, file watch, drag & drop,
  updater, vibrancy, system webview + Page API, i18n (ARB), RTL, a11y (tree built when AT
  asks; VoiceOver / Orca / NVDA; `ui.Tester` by role/name).
- Plugins (28 dirs): glass (Glass, Blur, ScrollEdge; Metal/HLSL/GLSL SPIR-V; CPU
  fallback), terminal (libghostty-vt), sqlite, screencapture (portal + PipeWire), lottie,
  loading, render, automation (`MYGO_AUTOMATION` socket + `mygo-automation` CLI),
  permissionflow, updater, fetch/websocket, game, audio plugins, camera, ...
- `lobe-mygo` (lobehub org): 70 catalog components, 13.3k non-test lines (plus 9.2k
  generated Lucide icons), tokens from `@lobehub/ui` 6.15.2 — built on the **pre-1.0**
  immediate API and pinned to mygo v0.10.0; PR #13 (open since 2026-12-14) moves it to
  v1.0.0-beta.13.

## 3. Layer-by-layer

| Surface | Electron renderer | MyGo 1.0 + lobe-mygo | State |
| --- | --- | --- | --- |
| Layout, text, icons | Flexbox, Center, Block, Grid, Text, Icon, Divider | Row/Column/Box/Grid, Text, Icon, styles | covered; brand icons need a data port |
| Controls | Button, ActionIcon, Input, TextArea, InputNumber, InputPassword, InputOTP, Select, AutoComplete, Checkbox, Radio, Switch, Slider, Segmented, ToggleGroup, SearchBar, HotkeyInput, ColorPicker, DatePicker, Form, Upload, EditableText | button, text-input, number-input, one-time-code-input, select, combobox, checkbox, radio, switch, slider, range-slider, segmented, toggle, search-field, shortcut-recorder, color-picker, date-input, date-range, form; upload = file chooser + drag/drop | covered / compose |
| Navigation | Tabs, SideNav, DropdownMenu, ContextMenu, Breadcrumb, Steps, Pagination, Anchor, Toc, Layout, DraggablePanel/SideNav | tabs, sidebar, menu-button, context-menu, breadcrumbs, stepper, split, history-buttons; pagination, toc, anchor compose | covered / compose |
| Overlays | Modal, Drawer, Popover, Tooltip, Toast, Alert, FloatingPanel, FloatingSheet, PreviewGroup | dialog, alert-dialog, popover, tooltip, toast, preview-card, scroll; drawer composes | covered / compose |
| Data display | Table/ProTable, Tree, List, SortableList, CodeEditor, CodeDiff, Highlighter, Markdown, Mermaid, MathFormula, Snippet, Statistic, Descriptions, Avatar, Badge, Tag, Empty, Skeleton, Result, QRCode, ImageGallery, Carousel, Video, FluentEmoji, FileTypeIcon | table, tree, outline, grid-view, list + reorder, editor + diff, markdown + syntax, avatar, badge, image, video; skeleton/empty/result/statistic/descriptions/carousel/qr compose; `ui/mask`, `ui/shader`, `Material` for special looks | covered; **gaps**: Mermaid, math typesetting, emoji |
| Charts | `@lobehub/charts` (recharts), 18 chart types | `ui/chart` primitives (scales, axes, marks, selection, downsampling, animation) | compose charts in lobe-mygo / app |
| Rich text / chat input | `@lobehub/editor` (Lexical + 29 plugins) | `ui/richtext` primitives + custom blocks (embed `ui/editor` for code blocks) | plugin set is app work |
| Terminal | xterm.js | `plugins/terminal` (libghostty-vt) | covered |
| Web pages | `<webview>`, iframe HtmlPreview, CDP | `ui.WebView` + Page API (WebKitGTK / WKWebView / WebView2) | spike 2 checks CDP parity |
| Drag & drop, motion | @dnd-kit, motion 14 | built-in drag & drop, transitions, motion, transforms | covered |
| a11y, i18n, RTL | ARIA, react-i18next, 18 locale dirs | AT tree on demand (Orca/NVDA/VoiceOver), ARB catalogs, RTL | covered; catalogs generated |
| A2UI, tool renderers, settings | `@lobehub/a2ui`, 47 builtin-tool packages, 37 settings sections | none (app surfaces) | parity ledger (030) |
| Shell / device | Electron main: 306 IPC endpoints | MyGo tray/menu/dialog/notification/shortcut/updater/deep link + plugins | Go ports (030) |

Of the 222 `@lobehub/ui` symbols the app imports, every one of the 30 most-used (89% of
import sites) has a MyGo 1.0 widget or a direct composition. The lower-frequency tail
holds the genuine gaps below.

## 4. Genuine gaps and where each lands

| Gap | What exists today | Resolution | Owner |
| --- | --- | --- | --- |
| Math typesetting (KaTeX 0.19.1) | `ui/markdown` shows TeX in code font; `Options.Math`, `InlineMath` hooks | supply renderer: KaTeX (268 KB JS) under goja, or a Go TeX layout; wrapper widget `MathFormula` | lobe-mygo / app |
| Mermaid (pele 1.13) | markdown `Code` hook per language | run pele (716 KB JS, the exact library the web app uses) under goja → SVG → image; or Go port | lobe-mygo / app |
| Emoji (emoji-mart data, `@lobehub/fluent-emoji`) | none; MyGo has `ui.Image` and plugins/lottie | data conversion + picker widget; animated emoji via lottie plugin | lobe-mygo |
| Shape drop-shadow (image viewer halo) | `style.BoxShadow` is rectangular; `Element.Blur`, `ui/shader`, `ui.Mask` exist | out-of-tree blur/shader widget; upstream PR if it belongs in core | lobe-mygo, then upstream |
| Chat composer plugin set | `@lobehub/editor` 7.3.2 + Lexical | port onto `ui/richtext`: token-field mentions, command-palette slash, blocks for files/charts/code, `ui/editor` for code blocks | app (P1) |
| A2UI renderer | `@lobehub/a2ui` 1.11.1 | map the A2UI basic catalog to MyGo widgets | app |
| Brand/provider icons | `@lobehub/icons` | generate SVG package from the icon source | lobe-mygo |
| WebView Page API vs Electron CDP | Electron webview + debugger | spike 2 -> upstream PR or fork patch | upstream / fork |
| Save dialog in the browser | web target only | not a desktop gap | — |

Notes on the stale lobe-mygo TODO (audited 2026-11-08 against v0.10):
"blocked on mygo" items are mostly no longer blocked — glass exists as a plugin, path
masks exist (`ui.Mask`), the eyedropper can use the screencapture plugin, and "Table, Tree,
CodeEditor, CodeDiff, Markdown, RichText, Chart, Command" are in MyGo 1.0's
`ui` / `ui/editor` / `ui/markdown` / `ui/chart`. What remains is the port to v1.0.

## 5. Component gap: @lobehub/ui 6.29.2 vs lobe-mygo

`@lobehub/ui` `es/` has ~127 component dirs; lobe-mygo's catalog has 70 components plus
home/registry/guides. Comparing the two catalogues (2026-12-31), 58 `@lobehub/ui` names
have no lobe-mygo catalog entry:

- **Wrappers MyGo 1.0 already supplies** (thin): `table`, `pro-table`, `tree`,
  `code-editor`, `code-diff`, `collapsible`, `combobox`, `video`, `html-preview`,
  `image-gallery`, `image-grid`, `anchor`, `toc`, `button-group`, `chip-select`,
  `descriptions`, `statistic`, `file-type-icon`, `material-file-type-icon`, `favicon`,
  `download-button`, `elapsed-time`, `animated-number`, `diff-stat`.
- **Effects over MyGo primitives**: `scroll-shadow` (`ui.Mask`), `progressive-blur`,
  `mask-shadow` (`glass.Blur`, `ui.Mask`), `glide-highlight` (motion).
- **Renderer gaps** (see §4): `math-formula`, `mermaid`, `emoji-picker`, `fluent-emoji`.
- **Editor / business composites** (app-level or late): `editor-slash-menu`, `a2ui`,
  `comparison-table`, `citation`, `follow-up`, `agenda`, `entity-card`, `event-card`,
  `profile-card`, `receipt-card`, `recipe-card`, `weather-card`, `video-embed`.
- **Providers/utilities, not widgets**: `config-provider`, `focus-scope`, `font-loader`,
  `freeze`, `global-focus-ring`, `motion-provider`, `flex`, `img`, `meta`, `a`, `spline`.

lobe-mygo has four names `@lobehub/ui` keeps inside other dirs: `input-number`,
`input-otp`, `input-password`, `text-area`. The app also imports 222 distinct symbols from
`@lobehub/ui` (sub-parts included); the component-level parity ledger starts from that
import list (script: diff `node_modules/@lobehub/ui/es` against the fork's catalog on
every `@lobehub/ui` bump).

## 6. Fork mechanics

MyGo core (decision 031):

- Same module path: Go requires a replacement module's `module` directive to match the
  path it replaces, so the MyGo fork keeps `module github.com/egoist/mygo`.
- Consume with `replace github.com/egoist/mygo => github.com/oneshinyboi/mygo <tag|sha>`
  in the app's go.mod (`replace` applies from the main module only).
- Branch per patch (`lobe/<topic>`) off an upstream tag; PR upstream the same week; drop
  when merged; budget ~10 patches / ~2k lines; monthly re-base.
- `internal/...` is not importable from outside the module — that is the one thing a
  patch branch can do that lobe-mygo cannot; everything on public `ui`/`style`/`shader`
  lives outside.

lobe-mygo (decision 032):

- Fork `github.com/oneshinyboi/lobe-mygo`; keep the upstream module path
  `module github.com/lobehub/lobe-mygo`; the app pins
  `replace github.com/lobehub/lobe-mygo => github.com/oneshinyboi/lobe-mygo <tag|sha>`.
- Base on MyGo v1.0.0-beta.19; upstream PR #13 (v1.0.0-beta.13 port, 406 files,
  +10,415/−8,659) is the reference/starting point if still unmerged.
- Rebase components on MyGo 1.0 widgets; delete hand-rolled Table/Tree/Editor/Markdown/
  Chart/Command instead of porting them; regenerate tokens from `@lobehub/ui` 6.29.2.

## 7. Still to verify

1. Spike 1: MyGo on this Niri/Wayland/RX 9070 machine (render, IME, clipboard, tray,
   global shortcuts portal, a11y, automation).
2. Spike 2: WebKitGTK Page API vs the Electron browser tool's CDP features.
3. Spike 4: assemble a chat screen over MyGo 1.0 (not lobe-mygo v0.10): streaming
   markdown, token field, sidebar, command palette — and re-run this gap list against it.
4. Whether lobe-mygo PR #13 merges; if not, fork it for the v1.0 port.
