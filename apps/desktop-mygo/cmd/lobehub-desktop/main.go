// lobehub-desktop is the native LobeHub desktop app. It opens one native
// window titled LobeHub showing the desktop shell drawn with MyGo's ui
// package: a left sidebar, a header naming the selected section and the
// section's placeholder content.
package main

import (
	"log"

	"github.com/egoist/mygo"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/app"
)

func main() {
	// The app is LobeHub to the desktop, not its binary's name.
	mygo.App.SetName(app.Title)
	opts := app.MainWindow()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(opts)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
