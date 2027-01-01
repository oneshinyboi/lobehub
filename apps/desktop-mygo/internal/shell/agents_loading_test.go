package shell

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// agentSkeletonBusy returns the Agents directory's loading list among the
// window's access nodes: the element marked busy in the content area.
func agentSkeletonBusy(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Busy && a.Bounds.X >= SidebarWidth && a.Bounds.W > 0 && a.Bounds.H > 0 {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// mustSkeletonBusy returns the Agents directory's busy loading list, failing
// the test when it is not shown.
func mustSkeletonBusy(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	list, ok := agentSkeletonBusy(tt)
	if !ok {
		t.Fatalf("no busy loading list in the content area; texts %q", tt.Texts())
	}
	return list
}

// agentSkeletonBands returns the pixel rows of a busy list's filled blocks:
// the rows inside the list's bounds where something is drawn, merged into
// bands top to bottom. The list's corner pixel is the content background.
func agentSkeletonBands(img *image.RGBA, list ui.AccessInfo) [][2]int {
	x0, y0 := int(list.Bounds.X), int(list.Bounds.Y)
	x1, y1 := x0+int(list.Bounds.W), y0+int(list.Bounds.H)
	bg := img.RGBAAt(x0+2, y0+2)
	var out [][2]int
	start := -1
	for y := y0; y < y1; y++ {
		drawn := false
		for x := x0; x < x1 && !drawn; x++ {
			if !samePixel(img.RGBAAt(x, y), bg) {
				drawn = true
			}
		}
		switch {
		case drawn && start < 0:
			start = y
		case !drawn && start >= 0:
			out = append(out, [2]int{start, y})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, [2]int{start, y1})
	}
	return out
}

// agentSkeletonBlocks returns one skeleton band's filled blocks: the
// contiguous runs of columns holding a drawn pixel, each measured as the
// rectangle its middle column and middle row span.
func agentSkeletonBlocks(img *image.RGBA, band [2]int, x0, x1 int, bg color.RGBA) []image.Rectangle {
	var out []image.Rectangle
	run := -1
	for x := x0; x <= x1; x++ {
		drawn := false
		if x < x1 {
			for y := band[0]; y < band[1] && !drawn; y++ {
				if !samePixel(img.RGBAAt(x, y), bg) {
					drawn = true
				}
			}
		}
		switch {
		case drawn && run < 0:
			run = x
		case !drawn && run >= 0:
			out = append(out, agentSkeletonBlock(img, run, x, band, x0, x1, bg))
			run = -1
		}
	}
	return out
}

// agentSkeletonBlock measures the block across the columns [left, right) of
// a band, at its middle column and middle row, where LobeHub's rounded
// blocks are at their full height and width.
func agentSkeletonBlock(img *image.RGBA, left, right int, band [2]int, x0, x1 int, bg color.RGBA) image.Rectangle {
	cx := (left + right - 1) / 2
	top := band[0]
	for top < band[1] && samePixel(img.RGBAAt(cx, top), bg) {
		top++
	}
	bottom := band[1] - 1
	for bottom > top && samePixel(img.RGBAAt(cx, bottom), bg) {
		bottom--
	}
	cy := (top + bottom) / 2
	l := left
	for l > x0 && !samePixel(img.RGBAAt(l-1, cy), bg) {
		l--
	}
	r := right - 1
	for r < x1-1 && !samePixel(img.RGBAAt(r+1, cy), bg) {
		r++
	}
	return image.Rect(l, top, r+1, bottom+1)
}

// readAgentSkeleton reads the loading skeleton from the rendered window:
// one entry per row of the busy list, holding that row's filled blocks left
// to right.
func readAgentSkeleton(tt *ui.Tester, list ui.AccessInfo) [][]image.Rectangle {
	img := tt.Image()
	x0, y0 := int(list.Bounds.X), int(list.Bounds.Y)
	x1 := x0 + int(list.Bounds.W)
	bg := img.RGBAAt(x0+2, y0+2)
	bands := agentSkeletonBands(img, list)
	out := make([][]image.Rectangle, 0, len(bands))
	for _, band := range bands {
		out = append(out, agentSkeletonBlocks(img, band, x0, x1, bg))
	}
	return out
}

// TestAgentsDirectoryLoadingSkeleton checks the Agents directory's loading
// state against LobeHub's AgentViewAllRowsSkeleton: eight placeholder rows
// in the content area, the list marked busy, each row the square avatar
// block, the name, role and description bars at LobeHub's per-row widths,
// the time bar and the two action cells — and no "Loading agents…" text.
func TestAgentsDirectoryLoadingSkeleton(t *testing.T) {
	title := "Researcher"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.Hold()
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	f.tt.Frame()

	list := mustSkeletonBusy(t, f.tt)
	if f.tt.HasExactText("Loading agents…") {
		t.Errorf("Loading agents… shown while loading; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Agents placeholder", "No agents yet", "Researcher", "Acme"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown while loading; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown while loading; texts %q", f.tt.Texts())
	}

	rows := readAgentSkeleton(f.tt, list)
	if len(rows) != agentSkeletonRows {
		t.Fatalf("skeleton rows = %d, want %d", len(rows), agentSkeletonRows)
	}
	// The busy list spans the content area right of the sidebar: eight 44
	// DIP rows (the 28 DIP avatar block, 8 DIP above and below) 2 DIP apart.
	if list.Bounds.X < SidebarWidth {
		t.Errorf("skeleton list at x=%v is not in the content", list.Bounds.X)
	}
	if got, want := list.Bounds.W, float32(1280-SidebarWidth-2*contentPadding); !near(got, want, 12) {
		t.Errorf("skeleton list width = %v, want the content width %v", got, want)
	}
	rowHeight := float32(agentSkeletonAvatarSize + 2*8)
	if got, want := list.Bounds.H, float32(agentSkeletonRows)*rowHeight+float32(agentSkeletonRows-1)*2; !near(got, want, 1) {
		t.Errorf("skeleton list height = %v, want %v", got, want)
	}

	listX := int(list.Bounds.X)
	// The columns LobeHub's AgentViewAllRowsSkeleton puts after the avatar:
	// the 240 DIP name column, the 200 DIP role column and the room left for
	// the description, the 88 DIP time column and the 64 DIP action column.
	contentW := float32(list.Bounds.W) - 2*12
	mainW := contentW - agentSkeletonTimeMinWidth - agentSkeletonActionWidth - 2*agentSkeletonGap
	descW := mainW - agentSkeletonAvatarSize - agentSkeletonNameWidth - agentSkeletonRoleWidth - 3*agentSkeletonGap

	nameColX := listX + 12 + agentSkeletonAvatarSize + agentSkeletonGap
	roleColX := nameColX + agentSkeletonNameWidth + agentSkeletonGap
	descColX := roleColX + agentSkeletonRoleWidth + agentSkeletonGap
	rowRight := listX + int(list.Bounds.W) - 12
	actionsX := rowRight - agentSkeletonActionWidth
	timeColX := actionsX - agentSkeletonGap - agentSkeletonTimeMinWidth
	timeX := timeColX + agentSkeletonTimeMinWidth - agentSkeletonTimeWidth
	actionGlyph := (agentSkeletonActionCell - agentSkeletonActionGlyph) / 2
	img := f.tt.Image()

	for i, blocks := range rows {
		if len(blocks) != 7 {
			t.Fatalf("row %d has %d skeleton blocks, want 7: %v", i, len(blocks), blocks)
		}
		avatar, name, role, desc, clock, first, second := blocks[0], blocks[1], blocks[2], blocks[3], blocks[4], blocks[5], blocks[6]

		// The 28 DIP square avatar block leads the row.
		if !near(float32(avatar.Dx()), agentSkeletonAvatarSize, 1.5) || !near(float32(avatar.Dy()), agentSkeletonAvatarSize, 1.5) {
			t.Errorf("row %d avatar block = %dx%d, want %dx%d", i, avatar.Dx(), avatar.Dy(), agentSkeletonAvatarSize, agentSkeletonAvatarSize)
		}
		if !near(float32(avatar.Min.X), float32(listX+12), 1.5) {
			t.Errorf("row %d avatar block at x=%d, want %d", i, avatar.Min.X, listX+12)
		}
		// The avatar block is square with rounded corners, not a circle: its
		// corner is the page background while its centre is drawn.
		bg := img.RGBAAt(listX+4, avatar.Min.Y-2)
		if !samePixel(img.RGBAAt(avatar.Min.X, avatar.Min.Y), bg) {
			t.Errorf("row %d avatar block corner is drawn square, want rounded", i)
		}
		if samePixel(img.RGBAAt(avatar.Min.X+avatar.Dx()/2, avatar.Min.Y+avatar.Dy()/2), bg) {
			t.Errorf("row %d avatar block centre is not drawn", i)
		}

		// The name bar: 14 DIP tall, 50 + (i%4)*10 % of the 240 DIP column.
		nameW := agentSkeletonNameWidth * float32(50+(i%4)*10) / 100
		if !near(float32(name.Dy()), agentSkeletonNameHeight, 1.5) {
			t.Errorf("row %d name bar height = %d, want %d", i, name.Dy(), agentSkeletonNameHeight)
		}
		if !near(float32(name.Dx()), nameW, 1.5) {
			t.Errorf("row %d name bar width = %d, want %.1f", i, name.Dx(), nameW)
		}
		if !near(float32(name.Min.X), float32(nameColX), 1.5) {
			t.Errorf("row %d name bar at x=%d, want %d", i, name.Min.X, nameColX)
		}

		// The role bar: 12 DIP tall, 40 + (i%3)*15 % of the 200 DIP column.
		roleW := agentSkeletonRoleWidth * float32(40+(i%3)*15) / 100
		if !near(float32(role.Dy()), agentSkeletonRoleHeight, 1.5) {
			t.Errorf("row %d role bar height = %d, want %d", i, role.Dy(), agentSkeletonRoleHeight)
		}
		if !near(float32(role.Dx()), roleW, 1.5) {
			t.Errorf("row %d role bar width = %d, want %.1f", i, role.Dx(), roleW)
		}
		if !near(float32(role.Min.X), float32(roleColX), 1.5) {
			t.Errorf("row %d role bar at x=%d, want %d", i, role.Min.X, roleColX)
		}

		// The description bar: 12 DIP tall, 30 + (i%5)*8 % of the room left.
		descWant := descW * float32(30+(i%5)*8) / 100
		if !near(float32(desc.Dy()), agentSkeletonDescHeight, 1.5) {
			t.Errorf("row %d description bar height = %d, want %d", i, desc.Dy(), agentSkeletonDescHeight)
		}
		if !near(float32(desc.Dx()), descWant, 1.5) {
			t.Errorf("row %d description bar width = %d, want %.1f", i, desc.Dx(), descWant)
		}
		if !near(float32(desc.Min.X), float32(descColX), 1.5) {
			t.Errorf("row %d description bar at x=%d, want %d", i, desc.Min.X, descColX)
		}

		// The time bar: 56 DIP by 12 DIP at the end of its column.
		if !near(float32(clock.Dx()), agentSkeletonTimeWidth, 1.5) || !near(float32(clock.Dy()), agentSkeletonTimeHeight, 1.5) {
			t.Errorf("row %d time bar = %dx%d, want %dx%d", i, clock.Dx(), clock.Dy(), agentSkeletonTimeWidth, agentSkeletonTimeHeight)
		}
		if !near(float32(clock.Min.X), float32(timeX), 1.5) {
			t.Errorf("row %d time bar at x=%d, want %d", i, clock.Min.X, timeX)
		}

		// The two action cells: 14 DIP blocks centred in 24 DIP cells 4 DIP apart.
		for j, glyph := range []image.Rectangle{first, second} {
			if !near(float32(glyph.Dx()), agentSkeletonActionGlyph, 1.5) || !near(float32(glyph.Dy()), agentSkeletonActionGlyph, 1.5) {
				t.Errorf("row %d action block %d = %dx%d, want %dx%d", i, j, glyph.Dx(), glyph.Dy(), agentSkeletonActionGlyph, agentSkeletonActionGlyph)
			}
			wantX := actionsX + j*(agentSkeletonActionCell+agentSkeletonActionGap) + actionGlyph
			if !near(float32(glyph.Min.X), float32(wantX), 1.5) {
				t.Errorf("row %d action block %d at x=%d, want %d", i, j, glyph.Min.X, wantX)
			}
		}

		// The rows sit 8 DIP in from the list's top, each 46 DIP below the
		// last: the 44 DIP row (28 DIP avatar, 8 DIP block padding either
		// side) and 2 DIP between rows.
		wantTop := int(list.Bounds.Y) + 8 + i*int(rowHeight+2)
		if !near(float32(avatar.Min.Y), float32(wantTop), 1.5) {
			t.Errorf("row %d avatar block at y=%d, want %d", i, avatar.Min.Y, wantTop)
		}
	}

	// Once the load answers, the skeleton goes and the cards show.
	f.stub.Release()
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText(title) })
	if _, ok := agentSkeletonBusy(f.tt); ok {
		t.Errorf("skeleton list still shown after the load; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestAgentsDirectoryEmptyState checks LobeHub's centred Empty block: with
// an empty account it reads "No agents yet" and with a search matching
// nothing "No search results found", centred in the content area below the
// search field, with no skeleton rows either way.
func TestAgentsDirectoryEmptyState(t *testing.T) {
	f := newSessionFixture(t, nil)
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the empty state", func() bool { return f.tt.HasExactText(agentsNone) })
	f.tt.Frame()

	// No skeleton rows remain on the loaded empty directory.
	if _, ok := agentSkeletonBusy(f.tt); ok {
		t.Errorf("skeleton list shown on the empty directory; texts %q", f.tt.Texts())
	}

	field, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel)
	if !ok {
		t.Fatalf("agent search field missing; texts %q", f.tt.Texts())
	}
	contentLeft := float32(SidebarWidth) + contentPadding
	contentRight := float32(1280) - contentPadding
	centreX := (contentLeft + contentRight) / 2
	contentBottom := float32(800) - contentPadding
	// The room below the search field, 16 DIP under it as the directory
	// column sets it: the Empty block is centred in that room.
	centreY := (field.Bounds.Y + field.Bounds.H + 16 + contentBottom) / 2

	contentBox := func(text string) ui.Rect {
		t.Helper()
		for _, a := range f.tt.AccessAll() {
			if a.Role == ui.RoleText && a.Name == text && a.Bounds.X >= SidebarWidth {
				return a.Bounds
			}
		}
		t.Fatalf("%q not shown in the content; texts %q", text, f.tt.Texts())
		return ui.Rect{}
	}
	assertEmptyText := func(text string) {
		t.Helper()
		box := contentBox(text)
		if got, want := box.X+box.W/2, centreX; !near(got, want, 2) {
			t.Errorf("%q centre x=%v, want the content centre %v", text, got, want)
		}
		if got, want := box.Y+box.H/2, centreY; !near(got, want, 2) {
			t.Errorf("%q centre y=%v, want the Empty block's centre %v", text, got, want)
		}
	}
	assertEmptyText(agentsNone)

	searchAgents(t, f.tt, "anything")
	if got := contentTexts(f.tt); !slices.Contains(got, agentsSearchEmpty) {
		t.Errorf("no-result text %q missing; content %q", agentsSearchEmpty, got)
	}
	if got := contentTexts(f.tt); slices.Contains(got, agentsNone) {
		t.Errorf("empty directory text shown beside the no-result text; content %q", got)
	}
	assertEmptyText(agentsSearchEmpty)
	if _, ok := agentSkeletonBusy(f.tt); ok {
		t.Errorf("skeleton list shown on the no-result directory; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
