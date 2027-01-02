package shell

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// AppearanceFileName is the theme choice's file name in the app's user data
// directory, beside config.json.
const AppearanceFileName = "appearance.json"

// The theme choices, as LobeHub's settingCommon.themeMode names them and as
// MyGo's theme module takes them.
const (
	themeModeSystem = string(mygo.ThemeSystem)
	themeModeLight  = string(mygo.ThemeLight)
	themeModeDark   = string(mygo.ThemeDark)
)

// The ThemeButton's wording, as LobeHub's setting locale has it.
const (
	themeMenuLabel  = "Theme"
	themeAutoLabel  = "Automatic"
	themeLightLabel = "Light"
	themeDarkLabel  = "Dark"
)

// sunIcon, moonIcon and alertTriangleIcon are Lucide's sun, moon and
// triangle-alert — the ThemeButton's glyphs for Light and Dark (Automatic
// uses the control bar's monitorIcon) and the sign-in Alert's.
var (
	sunIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>`))
	moonIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20.985 12.486a9 9 0 1 1-9.473-9.472c.405-.022.617.46.402.803a6 6 0 0 0 8.268 8.268c.344-.215.825-.004.803.401"/></svg>`))
	alertTriangleIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`))
)

// AppearancePath returns the appearance file's path beside configPath: the
// theme choice kept in the app's user data directory.
func AppearancePath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), AppearanceFileName)
}

// appearanceFile is what appearance.json holds.
type appearanceFile struct {
	Theme string `json:"theme"`
}

// initTheme sets up the ThemeButton's state — the theme choice, its menu and
// the appearance.json file it is saved in — and reads the saved choice into
// it. ApplyTheme gives the choice to the app's appearance, which the app
// does on its main thread as it starts and after each pick.
func (sh *Shell) initTheme(svc *auth.Service) {
	sh.themeMode = ui.NewSignal(themeModeSystem)
	sh.themeMenuOpen = ui.NewSignal(false)
	sh.themePath = ""
	if svc != nil {
		sh.themePath = AppearancePath(svc.ConfigPath())
	}
	sh.themeMode.Set(sh.loadThemeMode())
}

// ApplyTheme gives the theme choice to MyGo's theme module: ThemeSystem
// follows the system's appearance and the others force light or dark, as
// LobeHub's ThemeButton does. Call it on the main thread, before the window
// opens, so the app starts in the saved theme.
func (sh *Shell) ApplyTheme() {
	if sh.themeMode != nil {
		sh.applyTheme(sh.themeMode.Peek())
	}
}

// loadThemeMode reads the saved theme choice: Automatic when there is none or
// the file is unreadable.
func (sh *Shell) loadThemeMode() string {
	if sh.themePath == "" {
		return themeModeSystem
	}
	data, err := os.ReadFile(sh.themePath)
	if err != nil {
		return themeModeSystem
	}
	var f appearanceFile
	if json.Unmarshal(data, &f) != nil {
		return themeModeSystem
	}
	switch f.Theme {
	case themeModeLight, themeModeDark, themeModeSystem:
		return f.Theme
	}
	return themeModeSystem
}

// saveThemeMode writes the choice to appearance.json.
func (sh *Shell) saveThemeMode(mode string) {
	if sh.themePath == "" {
		return
	}
	data, err := json.Marshal(appearanceFile{Theme: mode})
	if err != nil {
		return
	}
	_ = writeUserDataFile(sh.themePath, append(data, '\n'))
}

// applyTheme gives the choice to MyGo's theme module. A themeApply hand-in
// (tests) replaces the module.
func (sh *Shell) applyTheme(mode string) {
	if sh.themeApply != nil {
		sh.themeApply(mode)
		return
	}
	mygo.Theme.SetSource(mygo.ThemeSource(mode))
}

// setThemeMode is the ThemeButton menu's pick: the choice is applied, saved
// to appearance.json and the menu closes.
func (sh *Shell) setThemeMode(mode string) {
	if sh.themeMode != nil {
		sh.themeMode.Set(mode)
	}
	sh.saveThemeMode(mode)
	sh.applyTheme(mode)
	if sh.themeMenuOpen != nil {
		sh.themeMenuOpen.Set(false)
	}
}

// themeModeLabel is a theme choice's menu label.
func themeModeLabel(mode string) string {
	switch mode {
	case themeModeLight:
		return themeLightLabel
	case themeModeDark:
		return themeDarkLabel
	}
	return themeAutoLabel
}

// themeModeIcon is the ThemeButton's glyph for a choice: Monitor for
// Automatic, Sun for Light, Moon for Dark.
func themeModeIcon(mode string) *ui.SVG {
	switch mode {
	case themeModeLight:
		return sunIcon
	case themeModeDark:
		return moonIcon
	}
	return monitorIcon
}

// connectionThemeButton is the account card's ThemeButton: a 28.8 DIP icon
// button showing the current choice's glyph, whose click opens the Automatic,
// Light and Dark menu to the right of the button, centred on it, as LobeHub's
// ThemeButton in UserInfo does.
func (sh *Shell) connectionThemeButton() {
	btn := ui.ButtonBase().
		Key("connection-theme").
		Label(themeMenuLabel).
		HasPopup(ui.PopupMenu).
		Style(connectionThemeButtonStyle)
	btn.OnClick(sh.toggleThemeMenu)
	btn.Children(func() {
		ui.Icon(func() *ui.SVG { return themeModeIcon(sh.themeMode.Get()) }).Style(s.Width(16), s.Height(16))
	})
	ui.Popover(btn, sh.themeMenuOpen, func(panel ui.Element) {
		panel.Key("connection-theme-menu")
		panel.Style(connectionThemeMenuPanel)
		sh.connectionThemeMenuItems()
	}, ui.Placement{Side: ui.SideRight, Align: s.Center})
}

// toggleThemeMenu opens or closes the ThemeButton's menu.
func (sh *Shell) toggleThemeMenu() {
	if sh.themeMenuOpen == nil {
		return
	}
	sh.themeMenuOpen.Set(!sh.themeMenuOpen.Peek())
}

// connectionThemeMenuItems fills the ThemeButton's menu: Automatic, Light and
// Dark, each with its glyph; picking one sets the theme.
func (sh *Shell) connectionThemeMenuItems() {
	for _, mode := range []string{themeModeSystem, themeModeLight, themeModeDark} {
		m := mode
		item := ui.ButtonBase().
			Key("connection-theme-option-" + m).
			Label(themeModeLabel(m)).
			Role(ui.RoleMenuItem).
			Style(connectionThemeMenuItem)
		item.OnClick(func() { sh.setThemeMode(m) })
		item.Children(func() {
			ui.Icon(themeModeIcon(m)).Style(s.Width(16), s.Height(16))
			ui.Text(themeModeLabel(m)).Style(connectionThemeMenuItemText)
		})
	}
}
