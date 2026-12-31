package app

import (
	"fmt"
	"os"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

// TestMain runs the tests on MyGo's fake desktop, where the credential
// store is an in-memory fake, and keeps them out of the real user data
// directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "lobehub-desktop-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	code := apptest.Run(m)
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// TestMainWindow checks the options of the app's one native window: titled
// LobeHub, 1280x800 by default and no smaller than 960x600, with the native
// shell as its content and no web page or persisted state.
func TestMainWindow(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	opts := MainWindow()
	if opts.Title != "LobeHub" {
		t.Errorf("Title = %q, want LobeHub", opts.Title)
	}
	if opts.Width != 1280 || opts.Height != 800 {
		t.Errorf("default size = %dx%d, want 1280x800", opts.Width, opts.Height)
	}
	if opts.MinWidth != 960 || opts.MinHeight != 600 {
		t.Errorf("minimum size = %dx%d, want 960x600", opts.MinWidth, opts.MinHeight)
	}
	if opts.Content == nil {
		t.Error("window has no native content")
	}
	if opts.URL != "" {
		t.Errorf("URL = %q, want no web page", opts.URL)
	}
	if opts.StateKey != "" {
		t.Errorf("StateKey = %q, want no persisted window state", opts.StateKey)
	}
}
