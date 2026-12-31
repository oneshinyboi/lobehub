# 033 — WebView harness access and page input: fork patches, trusted input accepted as a gap

Status: accepted (user, 2026-12-31)
Date: 2026-12-31
Relates to: 030 (foundation), 031 (MyGo patch policy), 032 (lobe-mygo fork), design/spikes-native-foundation.md

## Context

Spike 2 (design/spikes-native-foundation.md) measured what MyGo gives a `ui.WebView`
leaf and what the automation harness can see of it:

- The product's Go code holds a `*mygo.Page`: `Eval`, `CapturePage`, cookies/sessions,
  content rules, UA, zoom, permissions, downloads, window-open handler, find — all work.
  No input injection; no device-metrics emulation.
- The automation plugin cannot reach a `ui.WebView` inside a native-UI window: the
  window has no `Page()` of its own, so `eval` refuses ("shows native UI, not a web
  page"), `snapshot` sees one opaque `webview` element, automation pointer clicks do
  not reach the page, and the automation screenshot leaves a hole where the page draws.
- WebKitGTK has no public page-input API (checked exported symbols: no send/input
  function; internal synthesis entry points are not exported). GTK4 cannot fabricate
  GdkEvents (WebKit bug 212316: "synthesize events without creating GdkEvents, since
  that's no longer possible in GTK4"). WKWebView has no public input API either;
  WebView2 exposes pointer input only. Peers work around per platform (nsh: AppKit
  events to the WKWebView; nsgo: X11 XTest + InsertText fallback on Linux;
  71zone/mygo fork aimed at Page.SendMouse/SendKey/InsertText/InsertTextInto).
- WebKitGTK's only trusted input path is its WebDriver automation session
  (`webkit_web_context_set_automation_allowed`, `WebKitAutomationSession`,
  `is-controlled-by-automation`, WebKitWebDriver W3C actions) — an app-wide automation
  mode initiated by an external driver, not a normal-session API.

User decision (2026-12-31): accept the lack of trusted pointer input in the agent
browser as a known gap; do not do OS-level input; wire up what exists into the harness
and match the rest of the browser harness functionality where reasonably possible.

## Decision

### 1. Fork patches (our MyGo copy; thin fork per 031, PRs upstream)

- **P1 — automation reaches `ui.WebView`**: the automation plugin resolves a webview
  element inside a native-UI window and exposes Page-level operations — `eval`,
  `CapturePage` (and page read helpers as needed). The CLI/protocol gains a way to
  name the webview element (e.g. by snapshot ref/selector). This lets the
  evaluator/harness read and screenshot webview leaves the way it reads native UI.
- **P2 — editing commands on Page**: bind
  `webkit_web_view_execute_editing_command_with_argument` and expose e.g.
  `Page.ExecuteEditingCommand(cmd, arg)` / `InsertText` — `InsertText`,
  `InsertLineBreak`, `DeleteBackward`, `SelectAll`, `Paste` exist in the library and
  are the same path the Edit menu / IME commit uses. Real text insertion for focused
  editables; no mouse.
- **P3 — JS input helpers (app code, not MyGo)**: click at a point via
  `elementFromPoint` + pointer/mouse event dispatch; key via `KeyboardEvent`; fill via
  focus + value/`execCommand('insertText')`. Untrusted by definition.

### 2. Accepted gap

- The agent browser's click/press use JS-dispatch input (`isTrusted:false`, no user
  activation). Flows that require real input activation (popups, downloads, clipboard,
  fullscreen, sites that check `isTrusted`) are a known limitation; the tool reports
  the limitation. No OS-level input injection anywhere (no XTest/virtual pointer, no
  AppKit event synthesis, no SendInput).
- `setViewport` is approximated with `Page.SetZoomFactor` (layout width scales
  inversely, measured 912 → 608 at 1.5×); no device-metrics emulation. Recorded as an
  approximation, not parity.
- Both go into the parity ledger as accepted gaps / approximations, not verified items.

### 3. Harness wiring

- Evaluator drives native UI through `mygo-automation` snapshot/actions, and webview
  leaves through P1 (`eval`, capture); desktop screenshots for visual evidence.
- Browser-tool parity tests use the same bridge: page state via P1 eval, page
  screenshot via P1 capture (or compositor screenshot); clicking in tests goes through
  the same JS-dispatch path the product uses.
- No harness path uses OS-level input. Optional, not now: WebKit WebDriver automation
  mode as a separate harness mode if trusted-input behaviour ever needs verifying.

### 4. Parity map for the Electron browser tool (match where reasonable)

| Electron (webContents) | MyGo / our app | Status |
| --- | --- | --- |
| navigate, back/forward, reload | Page.LoadURL, GoBack/GoForward, Reload | exact |
| snapshot (SNAPSHOT_SCRIPT via executeJavaScript) | Page.Eval with the same script | exact |
| readPage, evaluate, waitFor | Page.Eval | exact |
| fill | Eval (+ InsertText editing command) | near (untrusted) |
| click | JS dispatch at element centre | degraded (untrusted) |
| press (key combos) | KeyboardEvent dispatch + explicit emulation (Enter → form.requestSubmit, Tab → next focus) | degraded |
| scroll | Eval scrollIntoView / scrollBy | exact |
| screenshot | WebView.CapturePage (+ crop) | exact |
| setViewport | SetZoomFactor | approximation |
| cookies, session partition | Session, Cookies.List/Set/Delete | exact |
| permissions deny, downloads, window.open, nav guard | SetPermissionHandler, OnWillDownload, SetWindowOpenHandler, OnWillNavigate | exact |
| user agent | UserAgent option / SetUserAgent | exact |
| content blocking | CompileContentRules + ContentRules | exact (block level only, no request rewriting) |
| find in page | FindInPage | exact |
| importChromeLoginData | read Chrome cookie SQLite → Cookies.Set | app port (not engine) |
| automation eval/screenshot of page in native UI | P1 patch | fork patch |

## Consequences

- The browser tool ports with one accepted behavioural gap (trusted input) and two
  approximations (viewport, JS-based keys). Everything else maps onto verified Page
  API calls.
- The MyGo fork carries two small patches (P1, P2), both candidates for upstream PRs.
- The evaluator can verify webview leaves through the same automation surface as the
  native UI.
- No OS-level input code anywhere in the app or harness.

## Revisit if

- A core LobeHub browser flow turns out to need user activation / trusted input (a
  site that refuses synthetic events), or upstream MyGo adds a WebView input API or
  automation reach; or WebKitGTK gains a public send-input API.
