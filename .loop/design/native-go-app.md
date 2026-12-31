# Native Go LobeHub desktop — design

Decision: `.loop/decisions/029-native-go-app-parity.md`. Superseded: `028`.

The app is a Go binary (`apps/desktop-mygo`, MyGo v0.10 native UI + lobe-mygo) that is a
client of the same LobeHub server as the Electron app. Native UI everywhere; `ui.WebView`
(WebKitGTK / WKWebView / WebView2) only where a web page is the content.

## Boundaries — native vs webview

**Native (lobe-mygo + MyGo `ui`)**: shell (window, titlebar, tray, menus, shortcuts, deep
links, updater), sidebar/navigation, chat and conversation (markdown stream, code, tool
cards), composer, agents, groups, topics/sessions, knowledge/files/pages/library/memory,
tasks/automations/inbox/channels, marketplace, evaluation, stats, all 37 settings
sections, login and onboarding screens.

**Webview (`ui.WebView`, native pane + native toolbar around it)**:

| Surface | What the user sees |
| --- | --- |
| Agent browser tabs (`BrowserSidebar`) | one `ui.WebView` per tab; URL bar, back/forward/reload native; agent actions via `Page.Eval`, `CapturePage`, input; third-party pages `Untrusted` |
| HTML artifacts / HTML doc preview (`HtmlPreview`, `HtmlDocumentFrame`) | the artifact HTML in a `ui.WebView` pane inside the native reader |
| MCP-App UI (`InlineMcpAppView`) | the app's HTML in an `Untrusted` `ui.WebView` inside the native tool card |
| OAuth / connector login (`ConnectorOAuthCtr`) | an auth window showing the provider's page; cookies stay in its webview session |

## Flow — S1 walking skeleton (one real path through every layer)

1. Launch → native sign-in screen. Sign in to the server in the **system browser** (OIDC
   PKCE), callback on loopback, tokens stored in the OS keychain.
2. Boot: fetch workspace list and agents (generated tRPC/REST client). Sidebar drawn with
   lobe-mygo; agent list populated.
3. Open an agent → topics list → messages render with `ui/markdown` (streaming), tool
   cards as native cards; composer (`ui/richtext`) accepts text and files.
4. Send → stream → the assistant message updates in place; every state (pending, streaming,
   error, stopped) has a native representation.
5. Click a link in a message → opens an in-app browser tab: native toolbar + one
   `ui.WebView`; the same webview is what the agent browser tool drives.

## States

- Empty: no workspace / no agents / no topics → native empty states with the primary action.
- Loading: skeletons (no spinners blocking the app).
- Error: inline error + retry; 401 → re-auth flow; offline → actions disabled with reason.
- Success: optimistic writes where the SPA has them (send, rename, pin), reconciled by the
  server response.

## Data

- The server is the source of truth (as in Electron).
- Local: OS keychain (tokens), SQLite (`plugins/sqlite`) for local records and app config,
  working directories and file cache on disk.
- Catalogs embedded: locales, model bank, tool manifests, templates (generated, drift
  checked in CI).

## Permissions

- OS: screen capture (macOS TCC / Windows consent / Linux xdg portal via
  `plugins/permissionflow` + `plugins/screencapture`), notifications, microphone if ASR,
  file access for working directories. Same prompts as Electron; never inert without a
  reason shown.

## Failure modes

- Network drop during stream → retry/resume; partial message kept.
- Webview crash → native error card in the pane with Reload; app unaffected.
- Local service crash (terminal, MCP stdio, gateway) → per-service restart, status in
  settings; the rest of the app keeps working.
- Upstream API change → codegen drift check fails CI before the UI breaks.

## Parity ledger

Generated from the app's own sources, stored beside the Go app:
`routes` (≈200) · `settings` (37) · `electron feature dirs` (13) · `ipc endpoints` (306).
Each: `todo | in-progress | verified | dropped(agreed)`. "100 % parity" ⇔ every item
verified against the Electron app at a pinned commit, via the oracle harness (Electron
Playwright/CDP ↔ native `mygo-automation`), screenshots + visible text/a11y tree per route.

## Slices

- **S1 — walking skeleton**: sign-in, workspace, agent list, chat stream in native
  markdown, composer, one `ui.WebView` browser tab. (Thinnest path through auth, API,
  native UI, streaming, i18n, webview.)
- **S2 — conversation**: topics/sessions, message actions (edit, regenerate, branch,
  delete, copy), model/provider switch, uploads and file tags.
- **S3 — agents**: create/edit/duplicate/delete, avatar/labels/visibility, groups,
  agent templates, marketplace browser.
- **S4 — knowledge & content**: knowledge bases and files, documents/pages, library,
  memory, artifacts viewer (HTML in webview, others native).
- **S5 — automation**: tasks, automations, inbox, channels/bots, evaluation, stats.
- **S6 — device**: local files/working dirs, terminal, MCP stdio, CLI agents
  (Claude Code / Codex), gateway registration, device streaming (Go WebRTC), screen
  capture, browser tool automation.
- **S7 — long tail**: settings (37 sections), hotkeys, appearance/themes, proxy,
  subscription accounts, webhooks, skills/tools, devices, environments, trash, labs, plus
  whatever the ledger still lists.
