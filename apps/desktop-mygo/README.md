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
