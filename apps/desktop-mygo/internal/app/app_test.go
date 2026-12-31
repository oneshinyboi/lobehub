package app

import "testing"

// TestMainWindow checks the options of the app's one native window: titled
// LobeHub, 1280x800 by default and no smaller than 960x600, with the native
// shell as its content and no web page or persisted state.
func TestMainWindow(t *testing.T) {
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
