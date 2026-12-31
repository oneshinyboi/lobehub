# Spikes — native foundation gate (2026-12-31)

Companion to decisions 030 (foundation) and 032 (lobe-mygo fork). Run in a private headless
niri desk (`niri-computer-use desk start agent`, 1920×1080) — no window on the operator's
desktop. Toolchains: Go 1.27.5; MyGo `v1.0.0-beta.19`; fcitx5 5.1.25 + mozc; Vulkan RADV
(RX 9070, PCI 1002:7550); WebKitGTK (system).

Desk notes: `niri-agent-desk` MCP was read-only against niri 26.12 (`acquire_desktop` →
`read_only`), so windows were observed via `desktop_state`/`screenshot` and driven via the
app's `mygo-automation` socket and `wtype` (compositor virtual keyboard). Spike sources:
`~/work/spikes/{s1-native,s2-webview,s4-chat}`, `~/work/spikes/bin/*`, `/tmp/spike3`.

## Spike 1 — MyGo on this machine: PASS (no kill)

App: native `ui` window (TextInput, buttons, Text labels), tray, global shortcut,
automation plugin. Observed in the desk:

- **Rendering**: window mapped (936×1048 tile), Vulkan/RADV drew native UI; screenshot
  verified dark theme, crisp text, CJK (`你好，世界 — MyGo`) and emoji-free fonts; no crash.
- **Input / signals**: automation `type` typed ASCII and CJK into `ui.TextInput` (signal +
  `ui.Textf` labels updated); button press incremented a counter; pointer drag selected
  text (`selection=0,3`); `Ctrl+A`/`Backspace` editing worked.
- **IME**: fcitx5 (isolated `XDG_CONFIG_HOME`, mozc profile) on the desk session bus +
  Wayland display; `wtype nihongo` → preedit `にほんご` + candidate window (`日本語`,
  `日本語字幕`, …); Space converted; Return committed → field value `日本語`. So
  `zwp_text_input_manager_v3` (MyGo) ↔ niri ↔ `zwp_input_method_manager_v2` (fcitx5) works.
- **Clipboard**: app → system (`wl-paste` returned `hello from mygo spike`) and system → app
  (`wl-copy 'from wl-copy 外部'` → `ReadText`). Both directions, CJK intact.
- **Automation**: `mygo-automation` snapshot (roles, keys, actions, bounds), focus, type,
  press, key, pointer down/move/up, wheel, screenshot (936×1010 PNG) all work over the
  socket; `trays` lists the tray (`t1 [tray] "MyGo Spike 1" id=spike1 menu`).
- **A11y**: AT-SPI bus of the desk exposes the window's tree (`niri-computer-use elements`:
  text field, labels, buttons — 12 elements with `interactive_only=false`). Note: MyGo
  buttons have no AT-SPI action name (window controls show `Click`); elements report
  `unmappable:tiled` only because the window is tiled.
- **Tray**: `NewTray` succeeds in-process; the desk has no StatusNotifier host, so the icon
  itself is not visible — needs the real shell (DMS) for the visual check.
- **Global shortcuts**: registration in the desk fails with MyGo's message "global
  shortcuts need an X11 session or a desktop with the GlobalShortcuts portal". The desk
  has neither. On the host session the portal advertises
  `org.freedesktop.portal.GlobalShortcuts` version **2** (read-only property query) and
  XWayland (xwayland-satellite) runs; end-to-end binding not exercised (it prompts).
  Residual risk: `niri-portals.conf` prefers gnome/gtk — whether gnome's GlobalShortcuts
  backend works on niri is unverified; niri also advertises `xx_hotkey_manager_v1`, which
  MyGo does not use.
- Warning seen (own bug): setting a `ui.Signal` from a goroutine logs a warning.

Verdict: PASS — rendering, input, IME, clipboard, automation and the a11y tree work on this
desktop. Not verified here: tray visuals, global shortcut binding (host-only).

## Spike 2 — WebKitGTK Page API vs the Electron browser tool: PASS with two reshapes

App: native `ui` window with `ui.WebView`; local HTTP origin `http://127.0.0.1:PORT`.
Go probe output (`/tmp/spike2-results.txt`):

- `Page.Eval` ✓ — title `Spike 2 Page`, body text incl. CJK, JS click → `clicked 1`,
  awaited promise (`fetch('/ok.js')` → status), ignores CSP.
- `WebView.CapturePage` ✓ — 24,283-byte PNG; visually correct.
- Content rules ✓ — `CompileContentRules` + `PageOptions.ContentRules`; `/blocked.png` never
  hit the server, img 0×0; `/ok.js` was requested.
- Cookies ✓ — `mygo.Cookies.Set{Name:"spike",Value:"v1",Domain:"127.0.0.1"}` →
  `document.cookie = "spike=v1"`; `Cookies.List(CookieFilter{URL})` sees it.
- `SessionState` ✓ (196 bytes); `PageOptions.UserAgent` / `SetUserAgent` ✓ (navigator UA);
  `SetZoomFactor(1.5)` → `ZoomFactor` 1.5 and `innerWidth` 912 → 608.
- Keyboard into the page ✓ (compositor `wtype`: Tab moved focus in-page; typing reached the
  input). Automation pointer click on webview coordinates only focused the webview element,
  not the page; `mygo-automation eval` refuses native-UI windows: "scripts reach only
  windows showing a web page, not web views inside native UI" (documented in SKILL.md).

Electron browser tool (`BrowserControlCtr`/`BrowserSidebarCtr`) vs MyGo/WebKitGTK:

| Electron call | What it does | MyGo/WebKitGTK |
| --- | --- | --- |
| `evaluate(guest, SNAPSHOT_SCRIPT)` | JS page snapshot | ✓ `Page.Eval` (script is pure JS) |
| `capturePage(rect)` | page screenshot | ✓ `WebView.CapturePage` (crop in Go) |
| `sendInputEvent` mouse (click) | real mouse input | ✗ no API — JS dispatch (untrusted, no user activation) or compositor input (needs focus) |
| `sendInputEvent` key (press/fill) | real key events | ✗ same |
| `enableDeviceEmulation` (setViewport) | fixed viewport + scale | ✗ no equivalent; `SetZoomFactor` approximates scale (layout width = panel / zoom) |
| permission deny / `will-download` / navigation guard | session policy | ✓ `SetPermissionHandler`, `OnWillDownload`, `OnWillNavigate`, `SetWindowOpenHandler` |
| partition (`fromPartition`), cookies | profile + cookies | ✓ `PageOptions.Session`, `Session.Cookies`, `mygo.Cookies` |
| user agent | override | ✓ `PageOptions.UserAgent` / `SetUserAgent` |
| content blocking (`webRequest`) | cancel unsupported main-frame URLs | ✓ content rules + `OnWillNavigate` |

Note: the browser tool does not use CDP; it uses `webContents` APIs (CDP appears only in
DevtoolsCtr tracing/GC). Browser-tool parity therefore hinges on the three ✗ rows.

Verdict: PASS with two reshapes: (1) agent-browser input (click/key/press) and setViewport
need a different mechanism (JS-dispatched events, an upstream MyGo input API, or
compositor-level input; zoom-based viewport approximation); (2) the parity harness cannot
`eval` into a native-UI `ui.WebView` through the automation plugin — needs an app-level
bridge or an upstream automation extension.

## Spike 3 — server contracts: PASS

REST: `oapi-codegen v2.9.0` on `packages/openapi/openapi.yml` (OpenAPI 3.1.0, 103,262 lines)
in **2.5 s** → 347,765 lines / 15.4 MB `api.gen.go`; **1,378** `WithResponse` methods;
module compiles (8.7 s cold) and `go vet` is clean. Caveat: one giant file (split per tag
with multiple outputs).

tRPC (live probe against `https://chat.veryshiny.net`, read-only):

- `GET /trpc/lambda/healthcheck` → `{"result":{"data":{"json":"i'm live!"}}}`;
  `?batch=1` → array; input is superjson: `?input={"json":{...}}`.
- `changelog.getPostById` returned `data.json` + `meta.values` (`date:["Date"]`,
  `image:["undefined"]`) → a Go client needs a superjson codec (Dates/undefined at least).
- Error envelope: `{"error":{"json":{"message", "code", "data":{"code","httpStatus","path"}}}}`.
- Router enumeration (Bun, `NODE_ENV=test` to dodge import-time DB env): aggregate
  `lambdaRouter._def.procedures` = **1,687** (1,039 mutations, 647 queries, 1 subscription
  `user.watchOnboardingGenerationProgress`); 1,553 with input; `z.toJSONSchema` worked for
  **1,510**, 54 failed on custom types (Date etc., fixable with `unrepresentable:"any"` or
  mapping). Outputs have **no** zod schema (TS return types) — outputs need TS type
  extraction or OpenAPI models.
- Streaming chat is not tRPC: `fetchSSE` POSTs `/webapi/chat/<provider>` (401 without auth,
  reachable) — plain `text/event-stream`; the only tRPC subscription is onboarding progress.

Verdict: PASS. REST codegen works; tRPC input schemas are machine-extractable; outputs and a
superjson codec remain real work; SSE is ordinary HTTP streaming.

## Spike 4 — composition over MyGo 1.0: PASS

App `~/work/spikes/s4-chat` (MyGo 1.0 only, no lobe-mygo): `ui.Sidebar` (workspace nav with
sections + tree a11y), header with `ui.Select` model picker and New chat button, `ui.List` of
messages (user bubble; assistant with `markdown.Stream`: headings, bold, lists, inline
code, syntax-highlighted go code block with Copy button), empty state with suggestion
buttons, composer: `ui.TextArea` (1–6 lines) + `ui.TokenField` (`@web` + Enter → chip with
Remove button) + icon buttons.

Verified via `mygo-automation`: fill → Send → streamed markdown appears in list
(list/listItem/text, `Code, go` group with `Copy code` button); token chip added; a11y
roles: tree/treeItem, popUpButton, list/listItem, textField multiline, comboBox, buttons.

Gaps observed (things the Lobe layer must add, not MyGo limits):

1. Lobe design tokens: default MyGo theme ≠ LobeHub colours/typography — needs the lobe-mygo
   theme regenerated from `@lobehub/ui` 6.29.2.
2. `ui.TextArea` draws its own border inside a card (double border) — solve with borderless
   field style (chat-glow does it via `s.Background(s.Transparent)`,
   `s.BorderColor(s.Transparent)`, `s.Focused(...)`).
3. Lobe-specific components to build: emoji picker, model picker with provider icons
   (`@lobehub/icons`), message action bar, reasoning/tool-call cards, attachments, sources.
4. Math renders as TeX text (documented in `ui/markdown`; a math typesetter is a
   lobe-mygo task via KaTeX/goja or a Go layout).
5. Fonts: system stack until the Lobe font/tokens layer lands.

Verdict: PASS — MyGo 1.0's own widgets compose a credible LobeHub chat screen without
lobe-mygo; the kit layer is a styling + composite task.

## Effect on the plan

- Spike gate of decision 030: **passed** (1, 3, 4 clear; 2 passes with the input/viewport
  reshape and the harness caveat). Keep MyGo as the pick.
- Before P0: decide the browser-tool input strategy (JS-dispatched events vs upstream MyGo
  input API/compositor) and add a harness bridge for eval into native-UI web views.
- Codegen: oapi-codegen per tag (split files); Bun script enumerates tRPC procedure inputs
  with `NODE_ENV=test`; outputs via TS type extraction (open item); superjson codec in Go.
- UI: use MyGo 1.0 directly for the shell (F-047); support the lobe-mygo fork port (032) in
  parallel.
