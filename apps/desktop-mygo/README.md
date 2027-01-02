# LobeHub desktop (MyGo)

The native LobeHub desktop app: a Go module on
[MyGo](https://github.com/egoist/mygo) `v1.0.0-beta.19` whose window is drawn
with MyGo's native `ui` package, with one window-level `ui.WebView` leaf for
the conversation working panel's Browser tab.

This is the programme's foundation slice: one native window titled `LobeHub`
(1280×800 by default, no smaller than 960×600) showing the desktop shell — a
left sidebar with the brand and the **Home**, **Agents**, **Library** and
**Settings** items, the selected section's content (LobeHub's Home surface in
**Home**, the Agents directory in **Agents**, the Docs surface in
**Library**, the settings surface in **Settings**), and the title bar's
controls. Colours come from the window theme's palette, so the shell follows
the system light and dark appearance through MyGo's default themes.

## Run

```sh
go run ./cmd/lobehub-desktop
```

## Check

```sh
go build ./...
go vet ./...
go test ./...
```

The shell's tests drive the view headlessly through `ui.Tester`.

## Title bar

Across the top of the window, above the sidebar and the content, is a 38 DIP
title bar row (`chrome-bar`, `TitleBarHeight` = 38 as the Electron app's
`TITLE_BAR_HEIGHT`) laid out as LobeHub's Electron `TitleBar` is on Linux. The
window has no OS title bar of its own: it is created with a hidden title bar
and no system window buttons (`TitleBarStyle: hidden`, `HideWindowButtons`),
and the row is the window's drag handle — a press on it, or on what it holds
that takes no press of its own, moves the window and a double click maximises
it.

Left to right the row holds:

- **NavigationBar** at the left, as wide as the sidebar less 12 DIPs (never
  narrower than LobeHub's 150 DIP collapsed width), with its three controls
  grouped at its right end: **Back** (`ArrowLeft`) and **Forward**
  (`ArrowRight`) walk the active tab's own view history, as LobeHub's per-tab
  routers do: every view change the tab shows (its sidebar section, an agent's
  chat, a conversation, the Docs surface's place, a settings tab) is recorded
  in that tab's history, switching tabs leaves every tab's history where it
  was, the controls are disabled when there is no entry in that direction,
  and a new navigation after going back discards the views ahead. The
  new-chat route a first send claims becomes the created conversation's entry
  in the tab's history, clearing or deleting a conversation turns its tabs
  over to the agent's new-chat route and drops the views that named it, and
  navigation skips a view that can no longer be shown, so an enabled Back or
  Forward always changes the view. The third control is the **Clock**: it
  opens the **RecentlyViewed** popover — LobeHub's `RecentlyViewed` list, 260
  DIPs wide, at most 320 DIPs high, with a **Pinned** section above a
  **Recent Pages** one (a divider between them while both show) and "No pages
  yet" when there are no pages at all. The recent pages are the routes the
  window has shown, newest first, deduplicated and cut to 20; a page's row
  leads with its route's icon (the agent's avatar on agent routes, the
  screen's Lucide icon elsewhere) and its title, the current page's row on the
  surface, and its **Pin** action shows while the row is hovered. Pinning
  moves a page out of Recent Pages into Pinned (at most 10, written to
  `pinned-pages.json` in the user data directory beside `drafts.json`, loaded
  on start) and **Unpin** moves it back to the front of Recent Pages — both
  from the row's own action, as LobeHub's Pin/Unpin do. Clicking a row shows
  that page and closes the popover. Ctrl+Y toggles the popover wherever the
  keyboard focus is — including inside the composer and the other text
  fields, which take the key before their own editing does (MyGo's text
  fields take Ctrl+Y as redo).
- The window's **tab strip**, filling the room between NavigationBar and the
  right cluster on every screen, as LobeHub's `TabBar` sits in its window
  `TitleBar`: every tab the window holds, in order (pinned pills first, then
  the flow tabs, the active one selected), the **New tab** `+` button after
  them and the overflow control when the tabs do not all fit. The tabs are
  window-global route tabs, as LobeHub's `TabBar`/`tabPages` store has them:
  each tab is a route (a screen) — Home, the Agents directory, an agent's new
  chat or a conversation, a Docs section or page, a Settings tab — titled by
  its route's meta (`Home`, `Agents`, the agent's name for its new chat,
  `<conversation> · <agent>` for a conversation, the Docs section or item,
  `My account` for the settings profile and the settings row's label
  otherwise) and led by its route's icon (the agent's avatar on agent routes,
  the screen's Lucide icon elsewhere). Navigating inside the window changes
  the active tab's route in place (its title and icon follow); the **New
  tab** `+` always opens a fresh **Home** tab at the end of the strip and
  activates it; a closed tab joins the window's closed stack, and Reopen
  closed tab (or Ctrl+Shift+T) restores the newest group at its old places
  with its pinned state kept, reusing a tab already open on that route. A
  lone tab is not closable. A window opens on one Home tab, and signing out
  resets the tabs to one tab on the screen shown. The conversation header —
  the agent's title, its ⋯ topic menu and the working panel toggles — is
  drawn below the title bar at the top of the content column, as LobeHub's
  conversation header sits below the title bar inside the conversation route.
- The **right cluster** at the bar's end: the connection status icon (a 24
  DIP button named and tooltipped as LobeHub's `RemoteStatus` is — Wifi
  "Currently using cloud sync" while signed in, WifiOff "Currently using
  local storage" signed out, Loader "Initializing..." while a sign-in is
  checked; clicking it opens the Connection drawer below), a 1 by 14 DIP
  divider 8 DIPs clear either side, and the **window controls** — LobeHub's
  `WinControl`, 112 DIPs wide with three 28 DIP buttons: **Minimize window**
  (`Minus`), **Maximize window** / **Restore window** (`Maximize2`,
  `Minimize2` while the window is maximized) and **Close window** (`X`, on
  the danger fill while hovered). The controls call the window's own minimize,
  toggle-maximize and close; the maximize button follows the window's
  maximize state.

Clicking the status icon opens LobeHub's **Connection drawer** (`Connection.tsx`
→ `LoginStep mode="status"`): a top drawer across the whole window, its
background the window's, with a 32 DIP close **X** 46 DIPs down at the right
(Escape closes it too) and the Connection panel centred in the window, 560
DIPs wide, its blocks 32 DIPs apart. The heading is LobeMessage's
`TypewriterEffect`: the mascot (48 DIPs) over a 24 DIP bold line typed a
grapheme every 64 ms, held 16 s, deleted a grapheme every 32 ms after a 1 s
empty-line pause and typed again on a loop, with the LoadingDots pulse
cursor after the text (one 24 DIP accent dot pulsing over 1.2 s, hidden on
the complete held sentence) and the description line 12 DIPs under the 40
DIP heading row.

Signed in, the heading is `Connected to your own server` — or `Connected to
LobeHub Cloud` when the server is the cloud — and the line under it is
`Syncing agents, groups, settings, and context with <server>.` (the cloud's
syncing sentence otherwise). Below (gap 32) sits the account card: the
user's avatar in a 36 DIP square, their name and handle on the secondary
fill rounded 8, and at the card's end the **ThemeButton** — a 28.8 DIP icon
button showing Lucide `Monitor` (Automatic), `Sun` (Light) or `Moon` (Dark)
whose click opens the Automatic / Light / Dark menu 140 DIPs wide to the
right of the button, centred on it; a pick calls MyGo's theme module
(`ThemeSystem`, `ThemeLight`, `ThemeDark`), is saved to `appearance.json` in
the user data directory and is applied again as the app starts. The last
row (64 DIPs below the card) holds **Sign out** (ghost, `LogOut`) at its
start and **Done** (primary) at its end; Done and the X close the drawer,
and Sign out signs out, closes the drawer and forgets its state (the
self-hosted URL field included), as LobeHub's Sign out leaves the drawer.

Signed out, the heading cycles LobeMessage's three sentences — `Sign in to
sync across devices`, `Keep your data synchronized everywhere`, `Your data
stays in your control` — over `Sign in to sync agents, groups, settings,
and context across all devices.`, and the method column holds a block
primary **Sign in to LobeHub Cloud** button (`Cloud`), the ghost `Connect to
your own LobeHub server instance` button and, once that is chosen in its
place, the **OR** divider, the description line again, the server URL field
(`Server URL`, placeholder `Enter your server URL (e.g.,
https://your-server.com)`) and the block primary **Connect to server**
(disabled while the field is empty). While a sign-in runs that method's
slot shows a disabled loading button — `Signing in...` for the cloud,
`Connecting...` for a server — over the phase line (`Waiting for
authorization...`, `Verifying credentials...`), the `Remaining: Ns`
countdown from the 120 s wait ticking down each second and a small ghost
**Cancel**; a failed attempt shows LobeHub's Alert — the warning triangle,
`Authorization failed` and the failure's message (the timeout line
`Authorization timed out, please try again` for a timeout) — with **Try
again**, which returns to that method's form with its URL kept. There is no
bottom row until signed in.

The row carries **no brand** (the brand is in the sidebar header), no Reload
button and no zoom controls. As in LobeHub, where those are application-menu
actions, they are the window's keys: **CmdOrCtrl+=** and **CmdOrCtrl+Plus**
zoom in, **CmdOrCtrl+-** zooms out and **CmdOrCtrl+0** resets the zoom to
100% (LobeHub's steps, 100 → 110 → 125 → 150 → 175 → 200 and 100 → 90 → 80 →
75 → 67 → 50; the zoom scales the native UI and stays across view changes);
**CmdOrCtrl+R** (and **CmdOrCtrl+Shift+R**) re-reads the current view's data
as opening it does — a chat conversation's conversations and its selected
conversation's messages from the server, the agents list in the Agents view,
the Docs surface's lists in the Library view, and nothing in the views with
no server data; a conversation's Browser tab reloads its page with its own
Reload control; **Alt+Left** and **Alt+Right** walk Back and Forward as the
History menu does.

The OS window title is `<active tab title> · LobeHub` for the active tab's
route, and bare `LobeHub` when the title is empty or is the brand, as
LobeHub's `useDesktopDocumentTitle` writes it.

## Sign in

The **Settings** section signs in to a configurable LobeHub server with the
same OIDC flow as the Electron app (`AuthCtr`): PKCE S256 and a random state,
the system browser opening `<server>/oidc/auth`, polling
`<server>/oidc/handoff` every 3 s for up to 2 minutes, then the code exchange
at `<server>/oidc/token`. The access and refresh tokens live only in the OS
credential store through `mygo.Secrets`; `config.json` in
`mygo.App.Path(mygo.PathUserData)` keeps the normalized server URL (default
`https://app.lobehub.com`). Stored tokens mean signed in on start, the access
token is refreshed with `grant_type=refresh_token` when it is within ten
minutes of expiry, and Sign out deletes the tokens and keeps the server URL.

For dev launchers and tests, setting `LOBEHUB_DESKTOP_AUTH_URL_FILE` makes the
app write the authorization URL to that file (mode 0600, atomically renamed)
instead of opening the browser, as the Electron app's
`LOBE_DESKTOP_AUTH_URL_FILE` does.

## Settings

Signed out, the Settings section is the account and sign-in panel above: the
server URL, **Sign in**, the phase while the browser sign-in runs and its
errors, with no settings sidebar and no Profile page.

Signed in, Settings is LobeHub's two-pane settings surface: a settings
sidebar on the left — the Settings section's own left pane, beside the
shell's sidebar — and the selected tab's page on the right.

The **settings sidebar** holds, from the top, the breadcrumb row — a **Home**
button that shows the Home surface's section and "Settings" — the search
field (placeholder `Search settings...`, named **Search settings**) and,
under it, LobeHub's setting rows grouped under the setting locale's category
titles: **Account** (My account — the signed-in user's avatar and name, or
`My account` while the profile has neither — Appearance, Conversation,
Hotkeys, Notifications, Memory), **Agent** (Provider, Service model, Skills,
Tools, Labels),
**Runtime** (Devices, Subscription accounts, Environments & vault),
**Connections** (MCP servers, Automations, Webhooks), **Data & developer**
(Statistics, Storage, Trash, API key) and **System & developer** (Proxy,
System tools, Diagnostics & debugging, OAuth apps, Labs, About). Each row
shows its Lucide icon (the rows that lead out of settings, Skills and MCP
servers, also carry LobeHub's outbound cue), the active row is highlighted
and the content pane shows the tab it selects. The sidebar's footer pins
`Signed in to <server>` and **Sign out** (with the auth error and **Retry**
when a session refresh failed).

Typing in the search field filters the setting rows by their label,
case-insensitively; a search matching no row shows LobeHub's
`No settings found for "<keyword>"` line, and clearing the field restores
every row.

The **content pane** heads the selected tab with its title. Only the
**Profile** tab has a page in this slice — heading `Profile` (auth
`profile.title`) under the sidebar's `My account` row (auth `tab.profile`),
the **Account** group card — and every other tab shows its heading alone
(their pages are follow-ups). The Profile page shows the signed-in user's profile
in LobeHub's rows, loaded from `GET /api/v1/users/me` (and the interests
from the user state's `interests`, `user.getUserState`, as the REST profile
carries none) when Settings opens:

- **Avatar** — the user's avatar picture, read-only, at the row's end (a
  `/webapi/...` path is fetched from the signed-in server).
- **Fullname** — edited inline; Enter in the field or leaving it saves with
  `PATCH /api/v1/users/me/profile` `{fullName}`.
- **Username** — edited inline, validated as LobeHub's row validates it
  (required, at most 64 characters, letters, digits and underscores) and
  saved the same way with `{username}`; a username another user holds (the
  server's 409) shows `Username is already taken`.
- **Interests** — LobeHub's onboarding interest areas as chips (Content
  creation, Programming & development, Design & creativity, Learning &
  research, Business & strategy, Marketing & promotion, Product &
  management, Sales & customer relations, Operations & admin, People & HR,
  Finance & legal, Creator economy, Investing & finance, Family & parenting,
  Health & habits, Hobbies & culture, Personal life — on while the user's
  interests hold the area), the user's own tags after them, and **Other
  fields** opening the custom tag field. Clicking a chip or adding a tag
  saves the list with the `user.updateInterests` mutation, LobeHub's own
  call.
- **Email address** — the current address and **Update email** as LobeHub's
  desktop row draws it: a link with the external-link icon that opens the
  web app's profile page, `<server>/settings/profile`, in the system
  browser. Desktop OIDC sessions are not bridged to Better Auth sessions, so
  the address is changed on the web page; there is no in-app change-email
  form.

The avatar upload, the password row, the SSO providers row and the Composio
authorizations row are not in this slice.

## Workspace and agents

While signed in, `internal/session` loads the first workspace and the agents
from the server: `GET <server>/api/v1/workspaces` and
`GET <server>/api/v1/agents`, each with
`Authorization: Bearer <access token>`, through the generated REST clients
(`internal/api/workspaces`, `internal/api/agents`). The access token comes
from `auth.Service.AccessToken`, which refreshes it through the existing
refresh path when it is within the ten-minute buffer and never writes it to
a file or a log; a 401 refreshes the token once and retries the requests.

The sidebar shows the first workspace's name. The **Agents** section shows
LobeHub's Agents directory (see below): "Loading agents…" while the request
runs, and the error message with a **Retry** button (which reloads both
requests) when loading failed. Signing out clears the workspace name, the
agents and the directory's search text.

## Agents directory

The **Agents** section is LobeHub's Agents directory in personal mode: the
section's `Agents` heading over a search field and a responsive wall of agent
cards, as LobeHub's `AgentViewAll` page and its `AgentCard` draw them.

The search field (placeholder `Search agent...`, named **Search agents**,
capped at 240 DIP, with a clear control while it holds text) filters the cards
as the user types: a card stays while its title or its description holds the
text, case-insensitively. A search matching no agent shows `No search results
found`; an empty agent list keeps `No agents yet`.

The cards are LobeHub's badge wall: as many columns as the content fits at a
260 DIP minimum, 16 DIP apart, one card per agent in server order. A card is a
button named with the agent's title (`Untitled agent` when its title is
blank) that opens the agent's chat. Its top is an 80 DIP straight-edged cover
band, tinted with the agent's avatar colour mixed toward the card's face —
the colour an `agent-avatar:<shape>:<colour>` choice picked, else the colour
LobeHub's generated character seeds from the agent's id — and the neutral
fill (`SurfaceHover`) when the agent has no avatar. A circular avatar — the
agent's first letter on its avatar colour, in LobeHub's 56 DIP ring with a 3
DIP rim in the card's face — straddles the band's bottom edge. Under it the
name is centred on one line, cut with an ellipsis, and the description is
centred in at most two lines. Under the pointer the card rises a DIP and
casts its shadow.

## Sidebar

The sidebar follows LobeHub's layout: a workspace header at the top, the
section list under it, the Favorites / Agents / Recents area below the
sections, and a footer at the bottom. The header and the footer do not scroll
with the section list.

The **header** shows the workspace (its avatar tile and the name from
`/api/v1/workspaces`) with a **Workspace menu** button; the menu offers
**Settings**, which shows the Settings section, and **Sign out**, which signs
out. Without a workspace (signed out) the header shows the brand `LobeHub`.

Every section row shows its Lucide icon before its label — the home icon for
the Home row, Bot for Agents, LibraryBig for Library and Settings for
Settings — and the selected section stays highlighted; clicking a row switches
to that section.

Under the sections, while signed in, the **Favorites / Agents / Recents** area
lists the workspace's agents under Favorites and Agents, and the account's
recent chats and pages under Recents:

- **Favorites** lists the agents the user starred (the star toggle at each
  agent row's end); like LobeHub, the group is hidden while nothing is
  starred. Its rows open the agent's chat.
- **Agents** lists every loaded agent in server order, a skeleton while the
  list loads and "No agents yet" for an empty list. A row opens the agent's
  chat (switching to the Agents section); its star adds the agent to or
  removes it from Favorites.
- **Recents** is LobeHub's sidebar Recents for the account, from
  `recent.getAll` with `{limit: pageSize + 1, types: "sidebar"}`: the newest
  chats (topics) and pages (documents), newest first, each with its type's
  icon (MessageCircleText for a chat, FileText for a page) and title — a chat
  row's icon tooltip names its agent. A chat row opens its conversation in
  the Agents section; a page row opens its Docs page in the Library section.
  Hovering a row reveals its `⋯` button and a right-click gives the same
  menu: Rename (a dialog saving `topic.updateTopic` / `document.updateDocument`)
  and Delete (a topic's confirmation asks `topic.hasTopicFiles` and shows
  "Also delete images and files uploaded in this topic" when it has files,
  deleting through `topic.removeTopic`; a page deletes through
  `document.deleteDocument`). Past the page size (default 10; the header's
  `Show` menu picks 5, 10, 15 or 20 items) the `More` row opens the All
  Recents drawer — a 280 DIP side panel below the title bar beside the
  sidebar with a `Search recent...` field filtering the account's 50 newest
  rows and `No search results found` when nothing matches. The section shows
  three skeleton rows while it loads, `Failed to load` with Retry when the
  load fails, collapses from its heading, hides while the account has no
  recent rows, and clears on sign-out.

Choosing an agent in Favorites or Agents opens its chat as the Agents
directory's cards do; the area follows the workspace and agents load (Reload
(CmdOrCtrl+R) or Retry reloads the rows; signing out clears the starred
agents and the Recents rows).

The **footer** at the bottom of the sidebar carries the **Help** (`?`) and
**Settings** (gear) entries. Help opens the account menu — **Settings** and
**Sign out** while signed in, **Sign in** while signed out — and Settings
shows the Settings section; the Settings section's own Sign out keeps working.
Being outside the scrolling section list, the footer stays reachable without
scrolling it.

## Agent sidebar (the nav panel on the agent route)

The left nav panel is one per-route panel, as LobeHub's: every non-agent route
shows the global sidebar described above (sections, Favorites / Agents /
Recents, footer), and the agent route — the Agents section with an agent's
chat open — swaps its content for the **agent's sidebar**, as LobeHub's
`NavPanel` shows `AgentSidebar` on `/agent/:id`. There is no second
conversations column: the agent's topics are listed in this sidebar and the
message column starts right at the content column's padding.

The agent sidebar holds, from the top:

- **Header** — a **Back** button (`ChevronLeft`) that leaves the agent's chat
  for the page it was opened from, as LobeHub's `backOrigin` does: the Agents
  directory when the agent was opened from the agent list (the chat closes),
  Home when opened from Home's sidebar or a prompt, the section the agent was
  opened in (Library, Settings), the agent opened before this one after an
  agent switch; opened with nothing before it, Home. The trail belongs to the
  tab, as LobeHub's `backOrigin` stacks are keyed by the tab: switching tabs
  and coming back leaves this tab's Back going to its own origin. Then the **agent switch**
  trigger (the agent's avatar, its name at 14 DIP weight 500 and a chevrons
  icon) and, on click, its popover: a `Search agent...` field; while it is
  empty, the recently used agents under the **Recent** label (`Recent`, at
  most five, never the open agent) and the loaded agents under **All** (the
  open agent's row filled and checked); a search narrows the All list alone
  and a search matching no agent shows `No search results found`. A pick
  opens that agent's chat.
- **Navigation rows** (36 DIP high, an 18 DIP icon in a 28 DIP box, label at
  14 DIP) — **Start new topic** (`MessageSquarePlus`; opens the agent's new
  chat, disabled while the composer is disabled) and **Search** (`Search`),
  which gives the Topics search field the focus.
- **Topics** — the section's collapse trigger: the `Topics` title (12 DIP
  weight 500) and the agent's conversation count (11 DIP, hidden at zero),
  expanded at start. Under it the topic search field (`Search topics...`,
  Enter searches `topic.searchTopics`, clearing leaves search mode), the
  loading line `Loading conversations…`, the load error with Retry, and the
  agent's conversations grouped as LobeHub groups an agent's topics: the
  favourite conversations under **Pinned** first, then the updated-time
  buckets — **Today**, **Yesterday**, **This week**, **This month**, then each
  earlier month of the current year under its name and each earlier year
  under the year — newest bucket first; an agent with no conversations shows
  LobeHub's `EmptyNavItem` in place of the list, a **Start new topic** row
  (plus glyph, 36 DIP) that opens the agent's new chat. Each group is an
  accordion (its 32 DIP header collapses and expands its rows). A conversation
  row is LobeHub's 36 DIP `NavItem`: the 28 DIP leading icon slot (an ordinary
  topic draws no glyph, so titles start 28 + 8 DIP in), the red `[Draft]` hint
  (12 DIP) while the conversation holds an unsent draft and the title; the
  open conversation's row is filled. No action buttons show at rest: hovering
  the row reveals its 24 DIP `⋯` menu, holding **Pin** (Unpin while pinned),
  **Rename** (an inline edit field) and **Delete** (Confirm and Cancel in the
  row). Clicking a row selects the conversation. **Show more** loads the next
  page of conversations while the agent has more than are loaded. A search's
  results take the place of the groups; a failed conversation action shows
  its error line.
- the **shared footer** (Help and Settings), outside the swapped content.

Switching to another section (or closing the chat with **Back to agents**)
brings the global sidebar back and turns the active tab's route to the
section shown; the title bar's tab strip stays in place.

## Home

The **Home** section (id `chats`) is LobeHub's Home screen, the way the web
app's home route and its Home components draw it: a greeting heading over a
prompt composer in the middle of the content area, on the measure LobeHub
gives the pair (max 760 px), with the starter suggestions under it. The
section's generic header is gone: the greeting is the page's heading.

The greeting follows LobeHub's greeting for the time of day — `Good morning.`
before noon, `Good afternoon.` before six, `Good evening.` otherwise — and
carries the signed-in user's name (`Good morning, Diamond.`) once the user
profile answered it through `GET /api/v1/users/me` (full name, else username,
else email). Signed out, or while the profile has no name, the greeting stays
the guest form. A failed profile request leaves the guest form and nothing
else.

While signed in with agents loaded, the **Home agent** selector sits above the
greeting: the agent the prompt goes to, its avatar and title, opening a popup
that lists the loaded agents. The home agent defaults to the first agent the
server listed (LobeHub's home addresses its inbox agent by default).

The composer is the prompt field named **Prompt** — placeholder `Ask, create,
or start a task` — with a round **Send** button (Lucide's arrow up) at the
card's end. Send is enabled while the prompt has text and a signed-in home
agent names a provider and a model; it stays disabled while signed out, while
no agent is loaded, and for an agent that names none — the card then notes `No
model configured`. Enter sends, Shift+Enter adds a newline and Cmd+Enter
submits too.

Sending is the chat composer's send: the prompt leaves the field, the active
tab navigates to the home agent's new-chat route in the **Agents** section
(the tab titled by the agent's name, the agent's title as the heading), the
user message shows and the request goes to `/webapi/chat/<provider>`; the
first send creates the conversation with `topic.createTopic` (title from the
prompt), saves the user message with `message.createMessage`, streams the
reply and saves it when it completes, and turns the tab's new-chat route into
the created conversation's route and title (`<prompt> · <agent>`). Back on the
title bar returns to the Home surface, Forward returns to the conversation. A
prompt with no agent to answer it (signed out, no agents loaded, an agent
without a model) stays in the field.

Under the composer are LobeHub's three starter suggestions — **Summarize
something**, **Make a plan**, **Research a topic**, with their description
lines under `Start with an idea` / `Choose a starting point or write your own
request.` — as LobeHub shows them while the user has no recent topics.
Clicking one puts its prompt in the composer and gives it the focus without
sending.

## Chat

Clicking an agent's card in the **Agents** directory (or a row in the sidebar's
groups) opens a new in-memory conversation for it: the header shows the
agent's Title, the message list (a `ui.List`)
holds the user's messages and the assistant's replies, and the assistant's
messages render with `ui/markdown` streaming (`markdown.Stream`), so partial
Markdown streams in. The composer is a `ui.TextArea` (one to six lines) with
a `ui.TokenField` for context chips and a **Send** button: Enter sends,
Shift+Enter adds a newline, Cmd+Enter sends through `OnSubmit`, the text
clears after sending, and the list follows the end of the conversation.

The header shows a **Model** control (a button named Model) labelled with the
current model's display name from the embedded model-bank catalog (its id
when the catalog has no card), initially the agent's Model and Provider, or
"No model configured" when the agent has none; it is disabled while a reply
streams and absent in a saved conversation's read-only history. Clicking it
opens a picker popup with a focused search field (Search models) and up to
50 rows of enabled chat models of enabled providers, matching the query
case-insensitively over the model's id and display name and the provider's
id and name; an empty query lists the first 50 ordered by provider name then
model display name, each row showing the model name and the provider name,
and more than 50 matches show the caption "N matches — type to narrow".
Picking a row sets an in-memory, per-agent model and provider override for
that agent's new chats: the header shows the picked model, "No model
configured" clears and Send becomes available; send, regenerate and retry
then post to `/webapi/chat/<override provider>` with the override's model and
provider (the agent's defaults otherwise). Each agent keeps its own override
while signed in, and signing out clears them.

Sending posts to `<server>/webapi/chat/<provider>` with
`Authorization: Bearer <access token>` (from `auth.Service.AccessToken`) and
the JSON body `{model, provider, messages, temperature: 1, stream: true}`,
the messages being the agent's SystemRole when non-empty, the prior
conversation and the new user message. The reply is read incrementally as
`text/event-stream`: text deltas grow the assistant message in place until
the stream ends (`data: [DONE]` or the end of the body; the server's own
LobeHub SSE events are read too). A 401 refreshes the token once and retries.
A non-2xx JSON error (`error.message` / `errorType`) or a stream error shows
an error line under the last message and re-enables Send. Signing out clears
the open chat, and tokens never appear in files, logs or the window.

## Working panel (Overview and Browser)

An open conversation's right-hand working panel, LobeHub's
`AgentWorkingSidebar`, sits beside the message column: a bordered, rounded
340 DIP column holding a tab strip — the **Overview** tab and the **Browser**
tab (Globe2, label `Browser`) — beside a **Close panel** control, with the
active tab's content under it. The chat header's right end carries the
**Overview** toggle, pressed while the panel renders (it opens the panel on
the Overview tab, or closes it), and, while the panel is not rendered, the
**Working panel** button, which opens the panel on the tab it last had. The
panel renders only while the message column keeps LobeHub's 300 DIP minimum
beside it — from a 944 DIP window up, since the sidebar, the gap, the padding
and the 340 DIP panel take 644 DIP (the agent's topics are listed in the
sidebar, not in a conversations column) — and below that the user's choice is
kept, so the panel returns when the window widens.

The **Overview** tab shows the Overview heading over LobeHub's empty state:
`Ready to work` and `Workspace activity and outputs will appear here as the
agent works.`

The **Browser** tab is LobeHub's browser panel for the conversation: a
toolbar of **Back**, **Forward**, **Reload** (which becomes **Stop loading**
while the page loads), an address field (`ui.TextInput`, labelled Address,
placeholder `Search or enter address`, Enter navigates) and **Open in system
browser**, above the page in the window's web view or, before any page is
opened, LobeHub's empty state — `Start browsing` over `Enter an address or
search above to open a page`; a load error shows a line under the toolbar.
Typing an address and pressing Enter loads it: an explicit `http://` or
`https://` URL or `about:blank` is used as given, a local address
(`localhost`, a `127.x` address or `[::1]`, with an optional port and path)
gets `http://`, text with spaces or no dot is a Bing search, anything else
gets `https://` in front, and an empty address does nothing. **Open in
system browser** hands the page's current URL to the system browser.

Each conversation keeps its own browser state — the address, the visited
URLs, its Back and Forward history and any load error; Back and Forward walk
that conversation's history, a redirect replaces the entry asked for and a
link click on the page adds a new one — and a draft's browser state is left
behind when its first send creates the topic, so the next new chat starts
empty. The shell keeps one browser page and one web view per window: a new
`*mygo.WebView` is made from the window
(`win.NewWebView(mygo.WebViewOptions{})`) when a conversation first shows its
Browser tab and destroyed with the window (signing out drops it). Every
conversation shares that one page, because MyGo 1.0.0-beta.19 on Linux paints
only the first live web view of a window: showing a conversation that has
opened a page re-loads its URL, and one with none shows the empty state. The
chrome drives the page through a small `page` interface (`LoadURL`, `Reload`,
`Stop`, `URL`, `IsLoading`), with an optional `pageEvents` (`OnChange`) it
follows for navigation and load changes, so the shell tests run headlessly
with a fake page and a `ui.TestWebView` (`SetBrowserFactory`).

## Library (Docs)

The **Library** section opens LobeHub's Docs surface — the resource manager
where pages and knowledge live: a Docs sidebar on the left, beside the
shell's own sidebar, and the selected place's content pane on the right. The
old placeholder texts are gone.

The **Docs sidebar** is headed by the breadcrumb **Library** (common
`tab.resource`: the home glyph, a chevron and "Library") over the section menu,
the sections in LobeHub's CategoryMenu order with their Lucide icons: **Home**
(House), **Drive** (HardDrive), **Knowledge bases** (LibraryBig) and **Works**
(ClipboardList), the active section highlighted. LobeHub also lists **Sandbox
storage** when the server runs the drive service and **Artboards** when the
server enables them; the shell reads neither the server config nor the
sandbox entitlement yet, so neither is known to be available and both stay
hidden. Clicking a section switches the content pane.

Under the menu the sidebar lists, from the server (while signed in):

- **Recent knowledge bases** — the knowledge bases `GET
/api/v1/knowledge-bases` (`KnowledgeBasesList`) returns, each with its
  status icon (the library glyph, or a lock for a private one) and name;
  selecting one shows the knowledge base. Under them **All knowledge bases**
  (ArrowRight) opens the Knowledge bases gallery.
- **My docs** — the signed-in user's own pages from `GET /api/v1/documents`
  (`DocumentsList` with `creator=self`, `standaloneOnly=true`, authored pages
  `sourceTypes=api`, newest updated first), each with its page or globe
  (HTML) icon; selecting one opens that document's Docs page
  (`/resource/page/:id`), its title (or `Untitled`) heading the content pane.
- **Shared docs** — in a workspace (the session holds a workspace), the pages
  teammates shared (`DocumentsList` with `creator=others`), or LobeHub's
  "No pages shared by teammates yet" when none are.

Opening the Docs surface while signed in loads the lists; a failed load shows
the error with **Retry** in the sidebar, Reload (CmdOrCtrl+R) re-reads the
lists, and signing out clears them.

The **Library** row lands on the **Knowledge bases** section — Library is
the single entry to the Docs surface (LobeHub's `PagesToDocsRedirect` sends
the old `/page` paths to `/resource`). The content pane heads the selected
place and shows its body:

- **Knowledge bases** — the gallery: the server's knowledge bases as
  LobeHub's `LibraryCard` cover cards, in server order — a cover tinted with
  the knowledge base's cover preset, the status icon and name, the
  description (or `No description`) and the `Updated <time>` line worded as
  dayjs's `fromNow()` does — or LobeHub's empty state (`No knowledge bases
yet`) when there are none. The list API's items carry no count fields, so
  the cards show what it gives. Selecting a card shows the knowledge base.
- **Home**, **Drive** and **Works** show their page heading only for now, and
  an opened knowledge base shows its name: their content, knowledge-base
  creation and the knowledge base's detail page are follow-ups.

Selecting a Docs section, a list row or a card switches the content pane and
records a view: the title bar's **Back** and **Forward** walk through the
visited places, and choosing the Library row again lands on the **Knowledge
bases** section again.
