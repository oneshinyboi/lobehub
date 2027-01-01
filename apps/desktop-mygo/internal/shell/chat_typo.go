package shell

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// typoActionLabel is the Plus menu's Formatting tool row: LobeHub's Typo
// action title (editor:actions.typobar.title). Turning it on shows the
// composer's formatting toolbar, LobeHub's editor Typo bar.
const typoActionLabel = "Formatting tool"

// The formatting toolbar's buttons: LobeHub's editor typobar labels
// (editor:typobar.*). Lobe's rich-text-only items — underline, link, image,
// table, TeX and undo/redo — do not belong in the plain-text Message field
// and stay out of it.
const (
	typoBoldLabel      = "Bold"
	typoItalicLabel    = "Italic"
	typoStrikeLabel    = "Strikethrough"
	typoBulletedLabel  = "Bulleted list"
	typoNumberedLabel  = "Numbered list"
	typoTaskLabel      = "Task list"
	typoQuoteLabel     = "Blockquote"
	typoCodeLabel      = "Inline code"
	typoCodeBlockLabel = "Code block"
)

// The inline marks the toolbar wraps the Message field's selection in.
const (
	typoBoldMarker   = "**"
	typoItalicMarker = "*"
	typoStrikeMarker = "~~"
	typoCodeMarker   = "`"
)

var (
	// typeIcon is Lucide's type icon, the glyph of the Plus menu's
	// Formatting tool row.
	typeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v16"/><path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2"/><path d="M9 20h6"/></svg>`))
	// typoBoldIcon is Lucide's bold icon, the glyph of the Bold button.
	typoBoldIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8"/></svg>`))
	// typoItalicIcon is Lucide's italic icon, the glyph of the Italic button.
	typoItalicIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="19" x2="10" y1="4" y2="4"/><line x1="14" x2="5" y1="20" y2="20"/><line x1="15" x2="9" y1="4" y2="20"/></svg>`))
	// typoStrikeIcon is Lucide's strikethrough icon, the glyph of the
	// Strikethrough button.
	typoStrikeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 4H9a3 3 0 0 0-2.83 4"/><path d="M14 12a4 4 0 0 1 0 8H6"/><line x1="4" x2="20" y1="12" y2="12"/></svg>`))
	// typoBulletedIcon is Lucide's list icon, the glyph of the Bulleted list
	// button.
	typoBulletedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h.01"/><path d="M3 12h.01"/><path d="M3 19h.01"/><path d="M8 5h13"/><path d="M8 12h13"/><path d="M8 19h13"/></svg>`))
	// typoNumberedIcon is Lucide's list-ordered icon, the glyph of the
	// Numbered list button.
	typoNumberedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M11 5h10"/><path d="M11 12h10"/><path d="M11 19h10"/><path d="M4 4h1v5"/><path d="M4 9h2"/><path d="M6.5 20H3.4c0-1 2.6-1.925 2.6-3.5a1.5 1.5 0 0 0-2.6-1.02"/></svg>`))
	// typoTaskIcon is Lucide's list-todo icon, the glyph of the Task list
	// button.
	typoTaskIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 5h8"/><path d="M13 12h8"/><path d="M13 19h8"/><path d="m3 17 2 2 4-4"/><rect x="3" y="4" width="6" height="6" rx="1"/></svg>`))
	// typoQuoteIcon is Lucide's message-square-quote icon, the glyph of the
	// Blockquote button.
	typoQuoteIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 14a2 2 0 0 0 2-2V8h-2"/><path d="M22 17a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 21.286V5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2z"/><path d="M8 14a2 2 0 0 0 2-2V8H8"/></svg>`))
	// typoCodeIcon is Lucide's code-xml icon, the glyph of the Inline code
	// button.
	typoCodeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m18 16 4-4-4-4"/><path d="m6 8-4 4 4 4"/><path d="m14.5 4-5 16"/></svg>`))
	// typoCodeBlockIcon is Lucide's square-dashed-bottom-code icon, the glyph
	// of the Code block button.
	typoCodeBlockIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 9.5 8 12l2 2.5"/><path d="M14 21h1"/><path d="m14 9.5 2 2.5-2 2.5"/><path d="M5 21a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2"/><path d="M9 21h1"/></svg>`))

	// chatTypoBarStyle is the formatting toolbar above the Message field: a
	// row of icon buttons, the look of LobeHub's Typo bar.
	chatTypoBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
		s.Padding(4),
		s.Radius(8),
		s.Background(s.Palette.Surface),
	)
	// chatTypoSwitchTrackStyle is the trailing switch of the Plus menu's
	// Formatting tool row: the 36×20 track its knob slides along, as
	// LobeHub's switch in a menu row.
	chatTypoSwitchTrackStyle = s.Of(
		s.Width(36),
		s.Height(20),
		s.NoShrink(true),
	)
)

// initChatTypoBar sets up the composer's formatting toolbar: off, so the
// composer starts as it was without the toolbar.
func (sh *Shell) initChatTypoBar() {
	sh.chatTypoBar = ui.NewSignal(false)
}

// chatPlusTypoItem adds the Plus menu's formatting group after the Goal
// item: a divider (key chat-plus-divider-typo) and the Formatting tool
// switch row (key chat-plus-typo) with the Type icon and its label, checked
// while the composer shows the formatting toolbar. The Advanced parameters
// row follows it in the same group. Clicking the row turns the toolbar on or
// off and closes the menu, as the Goal item does, so the toolbar it shows is
// ready to use.
func (sh *Shell) chatPlusTypoItem() {
	ui.Divider().Key("chat-plus-divider-typo")
	if sh.chatTypoBar == nil {
		return
	}
	row := ui.SwitchBase(sh.chatTypoBar).
		Key("chat-plus-typo").
		Label(typoActionLabel).
		Style(chatPlusItem)
	row.OnClick(sh.toggleChatTypoBar)
	row.Children(func() {
		ui.Icon(typeIcon).Style(s.Width(14), s.Height(14))
		ui.Text(typoActionLabel)
		ui.Spacer()
		sh.chatTypoSwitch()
	})
}

// toggleChatTypoBar is the Plus menu's Formatting tool row's click: it turns
// the composer's formatting toolbar on or off and closes the Plus menu.
func (sh *Shell) toggleChatTypoBar() {
	if sh.chatTypoBar == nil {
		return
	}
	sh.chatTypoBar.Set(!sh.chatTypoBar.Peek())
	sh.closeChatPlusMenu()
}

// chatTypoSwitch is the Formatting tool row's trailing switch: a small track
// that fills with the accent and moves its knob to the end while the
// formatting toolbar is on, drawn as ui.Switch draws one.
func (sh *Shell) chatTypoSwitch() ui.Element {
	track := ui.Box().Style(chatTypoSwitchTrackStyle)
	on := false
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		t := p.Theme()
		fill := t.Resolve(t.Border).Mix(t.Resolve(t.Text), 0.15)
		if on {
			fill = t.Resolve(t.Accent)
		}
		p.Fill(r, fill, r.H/2)
		const inset = 2
		d := r.H - 2*inset
		x := r.X + inset
		if on {
			x = r.X + r.W - inset - d
		}
		p.Fill(ui.Rect{X: x, Y: r.Y + inset, W: d, H: d}, s.RGB(255, 255, 255), d/2)
	})
	ui.Effect(func() {
		on = sh.chatTypoBar.Get()
		track.Repaint()
	})
	return track
}

// chatTypoBarView is the composer's formatting toolbar, above the Message
// field while the Formatting tool switch is on (key chat-typo-bar): Bold,
// Italic, Strikethrough, then Bulleted list, Numbered list and Task list,
// then Blockquote, then Inline code and Code block — icon buttons with
// LobeHub's typobar labels as their accessible names and tooltips, disabled
// while the composer is disabled. With the switch off nothing shows.
func (sh *Shell) chatTypoBarView() {
	if sh.chatTypoBar == nil {
		return
	}
	ui.Show(func() bool { return sh.chatTypoBar.Get() }, func() {
		ui.Row().Key("chat-typo-bar").Role(ui.RoleToolbar).Style(chatTypoBarStyle).Children(func() {
			sh.chatTypoTool("chat-typo-bold", typoBoldLabel, typoBoldIcon, func() {
				sh.chatTypoWrap(typoBoldMarker)
			})
			sh.chatTypoTool("chat-typo-italic", typoItalicLabel, typoItalicIcon, func() {
				sh.chatTypoWrap(typoItalicMarker)
			})
			sh.chatTypoTool("chat-typo-strike", typoStrikeLabel, typoStrikeIcon, func() {
				sh.chatTypoWrap(typoStrikeMarker)
			})
			ui.Divider()
			sh.chatTypoTool("chat-typo-bulleted", typoBulletedLabel, typoBulletedIcon, func() {
				sh.chatTypoPrefix(typoPrefixBullet)
			})
			sh.chatTypoTool("chat-typo-numbered", typoNumberedLabel, typoNumberedIcon, func() {
				sh.chatTypoPrefix(typoPrefixNumber)
			})
			sh.chatTypoTool("chat-typo-task", typoTaskLabel, typoTaskIcon, func() {
				sh.chatTypoPrefix(typoPrefixTask)
			})
			ui.Divider()
			sh.chatTypoTool("chat-typo-quote", typoQuoteLabel, typoQuoteIcon, func() {
				sh.chatTypoPrefix(typoPrefixQuote)
			})
			ui.Divider()
			sh.chatTypoTool("chat-typo-code", typoCodeLabel, typoCodeIcon, func() {
				sh.chatTypoWrap(typoCodeMarker)
			})
			sh.chatTypoTool("chat-typo-codeblock", typoCodeBlockLabel, typoCodeBlockIcon, func() {
				sh.chatTypoCodeBlock()
			})
		})
	})
}

// chatTypoTool is one formatting-toolbar button: an icon button with key
// key, the accessible name label (and the same tooltip), disabled while the
// composer is, which runs click.
func (sh *Shell) chatTypoTool(key, label string, icon *ui.SVG, click func()) {
	btn := ui.ButtonBase().
		Key(key).
		Label(label).
		Tooltip(label).
		Style(chatIconButton).
		OnClick(click)
	btn.Disabled(func() bool { return sh.chatComposerDisabled() })
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
	})
}

// chatTypoWrap wraps the Message field's selection in marker, as the Bold,
// Italic, Strikethrough and Inline code buttons do.
func (sh *Shell) chatTypoWrap(marker string) {
	sh.chatTypoApply(func(text string, start, end int) typoEdit {
		return typoWrapInline(text, start, end, marker)
	})
}

// chatTypoPrefix prefixes (or unprefixes) the lines the Message field's
// selection touches, as the list and Blockquote buttons do.
func (sh *Shell) chatTypoPrefix(kind typoPrefixKind) {
	sh.chatTypoApply(func(text string, start, end int) typoEdit {
		return typoPrefixLines(text, start, end, kind)
	})
}

// chatTypoCodeBlock wraps the lines the Message field's selection touches in
// a fenced code block, as the Code block button does.
func (sh *Shell) chatTypoCodeBlock() {
	sh.chatTypoApply(typoCodeBlock)
}

// chatTypoApply runs op over the Message field's text and selection and
// writes what it leaves back into the field: the text replaces the field's
// text (so the conversation's draft follows, as while typing), the selection
// it leaves is selected again and the field takes the focus back from the
// toolbar button. It does nothing while the composer is disabled — the
// toolbar is disabled then.
func (sh *Shell) chatTypoApply(op func(text string, start, end int) typoEdit) {
	if sh.chatInput == nil || sh.chatComposerDisabledPeek() {
		return
	}
	text := sh.chatInput.Peek()
	start, end := 0, utf8.RuneCountInString(text)
	if sh.chatComposer != nil {
		start, end = sh.chatComposer.TextSelection()
	}
	next := op(text, start, end)
	if sh.chatComposer != nil {
		sh.chatComposer.ReplaceText(0, utf8.RuneCountInString(text), next.text)
		sh.chatComposer.SetTextSelection(next.start, next.end)
		sh.chatComposer.Focus()
		return
	}
	sh.chatInput.Set(next.text)
}
