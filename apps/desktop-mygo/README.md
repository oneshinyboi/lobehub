# LobeHub desktop (MyGo)

The native LobeHub desktop app: a Go module on
[MyGo](https://github.com/egoist/mygo) `v1.0.0-beta.19` whose window is drawn
with MyGo's native `ui` package (no web page and no webview).

This is the programme's foundation slice: one native window titled `LobeHub`
(1280×800 by default, no smaller than 960×600) showing the desktop shell — a
left sidebar with the brand and the **Chats**, **Agents**, **Pages**,
**Library** and **Settings** items, a header naming the selected section, and
that section's placeholder content. Colours come from the window theme's
palette, so the shell follows the system light and dark appearance through
MyGo's default themes.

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
