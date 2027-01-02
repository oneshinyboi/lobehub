// lobehub-desktop is the native LobeHub desktop app. It signs in to a
// configurable LobeHub server through the system browser (OIDC with PKCE,
// tokens kept in the OS credential store) and opens one native window titled
// LobeHub showing the desktop shell drawn with MyGo's ui package: a left
// sidebar, a header naming the selected section and the section's content.
package main

import (
	"log"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/app"
)

func main() {
	// The app is LobeHub to the desktop, not its binary's name.
	mygo.App.SetName(app.Title)
	a := app.New()
	mygo.App.WhenReady(func() {
		a.Start()
		a.ApplyTheme()
		mygo.NewWindow(app.WindowOptions(a.Shell))
	})
	mygo.App.OnQuit(a.Stop)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
