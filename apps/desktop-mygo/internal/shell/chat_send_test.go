package shell

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// streamingChatFixture is a chat with an agent that can send: the chat chunks
// stream while the fixture holds them, so a test sees the generating state
// until it releases or stops the reply.
func streamingChatFixture(t *testing.T) *sessionFixture {
	t.Helper()
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Done")
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	return f
}

// inkInCircle counts the light glyph pixels of img inside the circle
// inscribed in box, over the button's accent face, and returns their
// bounding box.
func inkInCircle(img *image.RGBA, box ui.Rect) (count int, bounds image.Rectangle) {
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	radius := min(box.W, box.H) / 2
	first := true
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			dx, dy := float32(x)+0.5-cx, float32(y)+0.5-cy
			if dx*dx+dy*dy > (radius-1)*(radius-1) {
				continue
			}
			px := img.RGBAAt(x, y)
			// White ink (the button's AccentText) over the accent face: a
			// light pixel, its channels near each other and bright.
			if px.R < 150 || px.G < 150 || px.B < 150 {
				continue
			}
			count++
			if first {
				bounds = image.Rect(x, y, x+1, y+1)
				first = false
				continue
			}
			if x < bounds.Min.X {
				bounds.Min.X = x
			}
			if y < bounds.Min.Y {
				bounds.Min.Y = y
			}
			if x+1 > bounds.Max.X {
				bounds.Max.X = x + 1
			}
			if y+1 > bounds.Max.Y {
				bounds.Max.Y = y + 1
			}
		}
	}
	return count, bounds
}

// assertRoundPrimaryButton checks that a composer send-area button is
// LobeHub's 32 DIP round primary icon button: 32 by 32 DIP, its face an
// accent circle whose corners show the window background, and a light glyph
// over the face. It returns the glyph's ink pixels' bounding box, and the
// face's colour at the left of the glyph.
func assertRoundPrimaryButton(t *testing.T, tt *ui.Tester, btn ui.AccessInfo) (image.Rectangle, color.RGBA) {
	t.Helper()
	if btn.Bounds.W != 32 || btn.Bounds.H != 32 {
		t.Errorf("%s button bounds = %.0fx%.0f, want LobeHub's 32 DIP round button", btn.Name, btn.Bounds.W, btn.Bounds.H)
		return image.Rectangle{}, color.RGBA{}
	}
	img := tt.Image()
	cx, cy := int(btn.Bounds.X+btn.Bounds.W/2), int(btn.Bounds.Y+btn.Bounds.H/2)
	// The 14 DIP glyph covers the centre; the face shows just inside the
	// circle's left edge, outside the glyph.
	face := img.RGBAAt(cx-11, cy)
	if !saturated(face) {
		t.Errorf("%s button face at (%d, %d) = %v, want the theme's accent", btn.Name, cx-11, cy, face)
	}
	if corner := img.RGBAAt(int(btn.Bounds.X)+1, int(btn.Bounds.Y)+1); saturated(corner) {
		t.Errorf("%s button corner pixel = %v carries the accent; want a rounded corner showing the background", btn.Name, corner)
	}
	ink, glyph := inkInCircle(img, btn.Bounds)
	if ink == 0 {
		t.Errorf("%s button shows no glyph over its face", btn.Name)
	}
	return glyph, face
}

// TestShellChatSendButtonIsRoundIconButton checks the composer's Send
// control: LobeHub's 32 DIP round primary icon button named "Send" with the
// same tooltip (chat:input.send), disabled on an empty prompt, enabled once
// text is typed and sending on click. Its glyph is @lobehub/editor's 14x14
// SendIcon arrow, with no text label and no Stop shown while idle.
func TestShellChatSendButtonIsRoundIconButton(t *testing.T) {
	f := streamingChatFixture(t)

	send, ok := f.tt.AccessByRole(ui.RoleButton, sendActionLabel)
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if send.Name != sendActionLabel {
		t.Errorf("Send button name = %q, want %q", send.Name, sendActionLabel)
	}
	if !send.Disabled {
		t.Errorf("Send button enabled on an empty prompt: %+v", send)
	}
	glyph, disabledFace := assertRoundPrimaryButton(t, f.tt, send)
	// The Send glyph is the 14 DIP SendIcon arrow, wider than the 11 DIP
	// stop square.
	if glyph.Dx() < 12 || glyph.Dy() < 10 {
		t.Errorf("Send glyph ink = %dx%d, want the 14 DIP SendIcon", glyph.Dx(), glyph.Dy())
	}

	// An icon button has no text node: the only accessible node naming Send
	// is the button itself.
	for _, a := range f.tt.AccessAll() {
		if a.Name == sendActionLabel && a.Role != ui.RoleButton {
			t.Errorf("element %+v named Send outside the Send button; want no text label", a)
		}
	}

	// Nothing of the generating state shows while idle.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, stopActionLabel); ok {
		t.Errorf("Stop button shown while idle; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleStatus, runningIndicatorLabel); ok {
		t.Errorf("running indicator shown while idle; texts %q", f.tt.Texts())
	}

	// Typed text enables Send; clicking it sends the message.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello there")
	send, ok = f.tt.AccessByRole(ui.RoleButton, sendActionLabel)
	if !ok || send.Disabled {
		t.Fatalf("Send after typing = %+v (present %v), want enabled", send, ok)
	}
	_, enabledFace := assertRoundPrimaryButton(t, f.tt, send)
	if samePixel(disabledFace, enabledFace) {
		t.Errorf("Send face stays %v disabled and enabled; want an empty prompt to dim it", enabledFace)
	}
	// Hovering shows the tooltip "Send": the button's own name is not
	// described twice, so it shows as a tooltip.
	if err := f.tt.Hover(sendActionLabel); err != nil {
		t.Fatalf("hover Send: %v", err)
	}
	f.tt.Advance(time.Second)
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, sendActionLabel); !ok {
		t.Errorf("tooltip %q not shown on hovering Send", sendActionLabel)
	}
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()
	if err := f.tt.Click(sendActionLabel); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the chat request", func() bool { return len(f.stub.ChatRequests()) == 1 })
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStopButtonAndRunningIndicatorWhileStreaming checks the
// composer while a reply streams: LobeHub's Stop replaces Send — the same
// 32 DIP round primary button with the rounded-square glyph, named and
// tipped "Stop" — and the running indicator, a 12 DIP spinning loader with
// the status role and the name and tooltip "Agent is running", sits
// immediately left of the model chip. Clicking Stop returns to Send and
// removes the indicator.
func TestShellChatStopButtonAndRunningIndicatorWhileStreaming(t *testing.T) {
	f := streamingChatFixture(t)
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the reply mid-stream", func() bool {
		return f.sh.chatStreaming.Peek() && len(f.stub.ChatRequests()) == 1
	})

	// Send is gone; Stop takes its place.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, sendActionLabel); ok {
		t.Errorf("Send shown while a reply streams; want Stop in its place; texts %q", f.tt.Texts())
	}
	stop, ok := f.tt.AccessByRole(ui.RoleButton, stopActionLabel)
	if !ok {
		t.Fatalf("Stop button missing while streaming; texts %q", f.tt.Texts())
	}
	if stop.Name != stopActionLabel {
		t.Errorf("Stop button name = %q, want %q", stop.Name, stopActionLabel)
	}
	if stop.Disabled {
		t.Errorf("Stop button disabled while streaming: %+v", stop)
	}
	glyph, _ := assertRoundPrimaryButton(t, f.tt, stop)
	// The Stop glyph is LobeHub's rounded square at 0.34 of the 32 DIP
	// button: an 11 DIP square.
	if glyph.Dx() < stopGlyphSize-1 || glyph.Dx() > stopGlyphSize+1 || glyph.Dy() < stopGlyphSize-1 || glyph.Dy() > stopGlyphSize+1 {
		t.Errorf("Stop glyph ink = %dx%d, want the %d DIP rounded square", glyph.Dx(), glyph.Dy(), stopGlyphSize)
	}

	// The running indicator: a status named and tipped "Agent is running",
	// 12 DIP, immediately left of the model chip on the action row.
	indicator, ok := f.tt.AccessByRole(ui.RoleStatus, runningIndicatorLabel)
	if !ok {
		t.Fatalf("running indicator missing while streaming; texts %q", f.tt.Texts())
	}
	if indicator.Name != runningIndicatorLabel {
		t.Errorf("running indicator name = %q, want %q", indicator.Name, runningIndicatorLabel)
	}
	if indicator.Bounds.W != runningIconSize || indicator.Bounds.H != runningIconSize {
		t.Errorf("running indicator bounds = %.0fx%.0f, want LobeHub's %d DIP spinner",
			indicator.Bounds.W, indicator.Bounds.H, runningIconSize)
	}
	chip := modelButton(t, f.tt)
	if dy := indicator.Bounds.Center().Y - chip.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("running indicator center y=%.1f is not on the model chip's row center y=%.1f",
			indicator.Bounds.Center().Y, chip.Bounds.Center().Y)
	}
	if gap := chip.Bounds.X - (indicator.Bounds.X + indicator.Bounds.W); gap < -0.5 || gap > 16 {
		t.Errorf("model chip left edge to running indicator right edge gap = %.1f, want it immediately left of the chip", gap)
	}
	clear, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing; texts %q", f.tt.Texts())
	}
	if indicator.Bounds.X <= clear.Bounds.X {
		t.Errorf("running indicator at x=%.1f is not right of the Clear button at x=%.1f",
			indicator.Bounds.X, clear.Bounds.X)
	}
	if stop.Bounds.X <= chip.Bounds.X {
		t.Errorf("Stop at x=%.1f is not right of the model chip at x=%.1f", stop.Bounds.X, chip.Bounds.X)
	}

	// The indicator's spinner turns: its pixels move across frames, in the
	// theme's muted (tertiary) text colour rather than the accent.
	crop := image.Rect(
		int(indicator.Bounds.X)-2, int(indicator.Bounds.Y)-2,
		int(indicator.Bounds.X+indicator.Bounds.W)+2, int(indicator.Bounds.Y+indicator.Bounds.H)+2,
	)
	before := f.tt.Image().SubImage(crop)
	picker := imagePixels(before)
	f.tt.Advance(120 * time.Millisecond)
	after := f.tt.Image().SubImage(crop)
	if sameImage(picker, after) {
		t.Errorf("running indicator spinner did not turn across 120 ms")
	}
	if darkest := darkestPixel(after); saturated(darkest) {
		t.Errorf("running indicator ink = %v is saturated; want the muted text colour", darkest)
	}

	// Hovering it shows the same words as a tooltip.
	if err := f.tt.Hover(runningIndicatorLabel); err != nil {
		t.Fatalf("hover running indicator: %v", err)
	}
	f.tt.Advance(time.Second)
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, runningIndicatorLabel); !ok {
		t.Errorf("tooltip %q not shown on hovering the running indicator", runningIndicatorLabel)
	}
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()

	// Hovering Stop shows its tooltip "Stop".
	if err := f.tt.Hover(stopActionLabel); err != nil {
		t.Fatalf("hover Stop: %v", err)
	}
	f.tt.Advance(time.Second)
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, stopActionLabel); !ok {
		t.Errorf("tooltip %q not shown on hovering Stop", stopActionLabel)
	}
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()

	// Clicking Stop stops the stream: no Stop, no indicator, Send is back.
	if err := f.tt.Click(stopActionLabel); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped stream", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, stopActionLabel); ok {
		t.Errorf("Stop still shown after stopping; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleStatus, runningIndicatorLabel); ok {
		t.Errorf("running indicator still shown after stopping; texts %q", f.tt.Texts())
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, sendActionLabel)
	if !ok {
		t.Fatalf("Send button missing after stopping; texts %q", f.tt.Texts())
	}
	if send.Bounds.W != sendButtonSize || send.Bounds.H != sendButtonSize {
		t.Errorf("Send after stopping = %+v, want the 32 DIP round button back", send)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRunningIndicatorGoneAfterReplyFinishes checks that a reply
// that finishes on its own returns the composer to Send and removes the
// running indicator, leaving an empty prompt's Send disabled as before.
func TestShellChatRunningIndicatorGoneAfterReplyFinishes(t *testing.T) {
	f := streamingChatFixture(t)
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the reply mid-stream", func() bool {
		return f.sh.chatStreaming.Peek() && len(f.stub.ChatRequests()) == 1
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, stopActionLabel); !ok {
		t.Fatalf("Stop button missing mid-stream; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleStatus, runningIndicatorLabel); !ok {
		t.Fatalf("running indicator missing mid-stream; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Done")
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, stopActionLabel); ok {
		t.Errorf("Stop still shown after the reply finished; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleStatus, runningIndicatorLabel); ok {
		t.Errorf("running indicator still shown after the reply finished; texts %q", f.tt.Texts())
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, sendActionLabel)
	if !ok {
		t.Fatalf("Send button missing after the reply finished; texts %q", f.tt.Texts())
	}
	if !send.Disabled {
		t.Errorf("Send after the reply finished with an empty prompt = %+v, want disabled", send)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// imagePixels copies the pixels of an image, so a later frame does not
// change it.
func imagePixels(img image.Image) []color.RGBA {
	b := img.Bounds()
	out := make([]color.RGBA, 0, b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out = append(out, color.RGBAModel.Convert(img.At(x, y)).(color.RGBA))
		}
	}
	return out
}

// sameImage reports whether every pixel of img matches the copy in pixels.
func sameImage(pixels []color.RGBA, img image.Image) bool {
	b := img.Bounds()
	if len(pixels) != b.Dx()*b.Dy() {
		return false
	}
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if color.RGBAModel.Convert(img.At(x, y)).(color.RGBA) != pixels[i] {
				return false
			}
			i++
		}
	}
	return true
}

// darkestPixel returns the pixel of img with the smallest channel sum.
func darkestPixel(img image.Image) color.RGBA {
	b := img.Bounds()
	darkest := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	sum := 766
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if s := int(px.R) + int(px.G) + int(px.B); s < sum {
				sum, darkest = s, px
			}
		}
	}
	return darkest
}
