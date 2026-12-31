// Package app assembles the LobeHub native desktop app: its main window and
// the shell it shows.
package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/shell"
)

// The main window's title, default size and minimum size, in DIPs.
const (
	Title         = "LobeHub"
	DefaultWidth  = 1280
	DefaultHeight = 800
	MinWidth      = 960
	MinHeight     = 600
)

// MainWindow returns the options of the LobeHub main window, showing a new
// shell.
func MainWindow() mygo.WindowOptions {
	return WindowOptions(shell.New())
}

// WindowOptions returns the options of the main window showing sh: one
// native window titled LobeHub, 1280x800 by default and no smaller than
// 960x600, with no web page.
func WindowOptions(sh *shell.Shell) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:     Title,
		Width:     DefaultWidth,
		Height:    DefaultHeight,
		MinWidth:  MinWidth,
		MinHeight: MinHeight,
		Content:   ui.View(sh.View),
	}
}
