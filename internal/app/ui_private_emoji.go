package app

import (
	"runtime"
	"slices"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var privateEmojiGlyphs = []string{
	"😀", "😂", "😊", "😍", "❤️", "👍", "🎵",
	"😁", "😆", "😅", "🤣", "😉", "😎", "🎧",
	"🥰", "😘", "🤔", "😮", "😴", "😭", "😤",
	"😢", "🙃", "😋", "😜", "😇", "🙄", "😬",
	"👋", "🙌", "👏", "🙏", "💪", "✌️", "🤝",
	"💖", "💔", "💕", "🔥", "✨", "⭐", "🎉",
	"🎶", "🎤", "🎸", "🎹", "🥁", "🎼", "💿",
	"🌙", "☀️", "☕", "🍕", "🎂", "🐱", "🐶",
}

func privateEmojiGlyph(glyph string, size float32) {
	look := []s.Attr{s.FontSize(size), s.SingleLine(true)}
	if runtime.GOOS == "windows" {
		look = append(look, s.Font("Segoe UI Emoji"))
	}
	ui.Text(glyph).Style(look...)
}

func (a *app) privateEmojiGrid(chat *privateChat, ink paneInk) {
	glyphs, key := privateEmojiGlyphs, "emoji-list"
	small, classic := a.dm.stickers.smallEmoji.Get(), a.dm.stickers.classic.Get()
	if small {
		glyphs, key = privateSmallEmojiMarkers, "small-emoji-list"
	} else if classic {
		glyphs, key = privateClassicEmojiMarkers, "classic-emoji-list"
		small = true
	}
	ui.ScrollView().Key(key).Style(s.Grow(1), s.MinHeight(0), s.Gap(3)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for row := range slices.Chunk(glyphs, 7) {
			ui.Row().Style(s.Height(35), s.Gap(4)).Children(func() {
				for _, glyph := range row {
					open := a.dm.stickers.openSignal().Get()
					var tile ui.Element
					if open {
						label := "插入 Emoji：" + glyph
						if small {
							label = "插入表情：" + glyph
						}
						tile = ui.ButtonBase().Key(glyph).Label(label)
					} else {
						tile = ui.Row().Key(glyph).Style(s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
					}
					tile.Style(s.Width(40), s.Height(35), s.Radius(8), s.Overflow(s.Clip))
					if open {
						tile.Style(s.Hover(s.Background(ink.hover)))
					}
					tile.Children(func() {
						if !small {
							privateEmojiGlyph(glyph, 24)
						} else if bmp := a.privateSmallEmojiBitmap(glyph); bmp != nil {
							size := float32(28)
							if classic {
								size = 22 // NetEase serves these at 21 pixels
							}
							ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size))
						}
					})
					if open {
						tile.OnClick(func() { a.insertPrivateEmoji(chat, glyph) })
					}
				}
			})
		}
	})
}

func (a *app) insertPrivateEmoji(chat *privateChat, glyph string) {
	d := &a.dm
	draft := []rune(chat.draft)
	start, end := len(draft), len(draft)
	// Where the caret is in the composer, as its text area says it, or
	// where the app last put it.
	if d.composer != nil && d.composer.Valid() {
		start, end = d.composer.TextSelection()
	} else if caret := d.stickers.emojiCaret; caret != nil {
		start, end = *caret, *caret
		start = max(0, min(start, len(draft)))
		end = max(start, min(end, len(draft)))
	}
	glyphSize := utf8.RuneCountInString(glyph)
	if len(draft)-(end-start)+glyphSize > 1000 {
		return
	}
	chat.draft = string(draft[:start]) + glyph + string(draft[end:])
	if chat.draftSig != nil {
		chat.draftSig.Set(chat.draft)
	}
	if d.composer != nil && d.composer.Valid() {
		// The caret after what was put in, once the field has its text.
		caret, field := start+glyphSize, d.composer
		ui.Current().After(0, func() { field.SetTextSelection(caret, caret) })
	}
	caret := start + glyphSize
	d.stickers.emojiCaret = &caret
	d.stickers.openSignal().Set(false)
	d.composer.Focus()
}
